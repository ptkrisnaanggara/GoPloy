package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
	"github.com/ptkrisnaanggara/goploy/internal/store/db"
)

// Automatic updates: once a day, in the hour the operator picked, the master checks for a newer
// release (or newer main on nightly) and runs the same cluster update the console's Update button
// does. It never interrupts a deployment: while one runs it waits and tries again a few minutes
// later, within the same hour.

const autoUpdateSettingKey = "auto_update_settings"

// autoUpdateRetryAfter keeps a day's attempt to one: the hour window is an hour wide, so anything
// above that and below a day works.
const autoUpdateRetryAfter = 20 * time.Hour

// AutoUpdateSettings is the schedule and what the last attempt did.
type AutoUpdateSettings struct {
	Enabled bool `json:"enabled"`
	// Hour is the UTC hour (0-23) in which an update may start.
	Hour          int    `json:"hour"`
	LastAttemptAt string `json:"lastAttemptAt,omitempty"`
	LastResult    string `json:"lastResult,omitempty"`
}

func loadAutoUpdate(ctx context.Context, orch *orchestrator.Orchestrator) AutoUpdateSettings {
	s := AutoUpdateSettings{Hour: 3}
	if row, err := orch.Queries().GetSetting(ctx, autoUpdateSettingKey); err == nil && row.Value != "" {
		_ = json.Unmarshal([]byte(row.Value), &s)
	}
	return s
}

func saveAutoUpdate(ctx context.Context, orch *orchestrator.Orchestrator, s AutoUpdateSettings) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = orch.Queries().SetSetting(ctx, db.SetSettingParams{Key: autoUpdateSettingKey, Value: string(b)})
	return err
}

// autoUpdateDue says whether now is inside the chosen hour and today's attempt has not been made.
func autoUpdateDue(s AutoUpdateSettings, now time.Time) bool {
	if !s.Enabled || now.UTC().Hour() != s.Hour {
		return false
	}
	if s.LastAttemptAt == "" {
		return true
	}
	last, err := time.Parse(time.RFC3339, s.LastAttemptAt)
	return err != nil || now.Sub(last) >= autoUpdateRetryAfter
}

// autoUpdater holds what one check needs, so tests can stand in for GitHub and the cluster.
type autoUpdater struct {
	orch          *orchestrator.Orchestrator
	now           func() time.Time
	updateRunning func() bool
	activeDeploys func(ctx context.Context) (int, error)
	checkVersion  func(ctx context.Context) SystemVersionResponse
	start         func(ctx context.Context) (*OTARun, *updateRefusal)
}

func newAutoUpdater(orch *orchestrator.Orchestrator, coord *otaCoordinator) *autoUpdater {
	return &autoUpdater{
		orch: orch,
		now:  time.Now,
		updateRunning: func() bool {
			cur := coord.Current()
			return cur != nil && cur.State == "running"
		},
		activeDeploys: func(ctx context.Context) (int, error) {
			active, err := orch.ActiveDeployments(ctx, nil)
			return len(active), err
		},
		checkVersion: func(ctx context.Context) SystemVersionResponse {
			versionCacheMu.Lock()
			cachedVersionInfo = nil
			lastVersionCheck = time.Time{}
			versionCacheMu.Unlock()
			return getOrCheckSystemVersion(ctx)
		},
		start: func(ctx context.Context) (*OTARun, *updateRefusal) {
			return startClusterUpdate(ctx, orch, coord, nil, "", "auto")
		},
	}
}

// tick makes today's attempt when it is due and returns what happened ("" when nothing was due).
func (a *autoUpdater) tick(ctx context.Context) string {
	s := loadAutoUpdate(ctx, a.orch)
	now := a.now()
	if !autoUpdateDue(s, now) {
		return ""
	}

	// Waiting on something that ends by itself is not today's attempt: try again on the next tick.
	if a.updateRunning() {
		return "waiting: an update is already running"
	}
	if n, err := a.activeDeploys(ctx); err == nil && n > 0 {
		return fmt.Sprintf("waiting: %d deployment(s) running", n)
	}

	// From here on this is the attempt; it is recorded first, because a master update restarts this
	// server and the restarted one must not start it again.
	s.LastAttemptAt = now.UTC().Format(time.RFC3339)
	v := a.checkVersion(ctx)
	switch {
	case v.UpdateStatus == updateUpToDate:
		s.LastResult = "Up to date (" + v.CurrentVersion + ")."
	case !v.UpdateAvailable:
		s.LastResult = "Could not check for updates; GitHub may be unreachable. Trying again tomorrow."
	default:
		s.LastResult = "Updating to " + v.LatestVersion + "."
		_ = saveAutoUpdate(ctx, a.orch, s)
		run, refusal := a.start(ctx)
		switch {
		case refusal != nil:
			s.LastResult = "Update to " + v.LatestVersion + " not started: " + refusal.Msg
		case run != nil:
			s.LastResult = "Started the update to " + v.LatestVersion + "."
		}
	}
	_ = saveAutoUpdate(ctx, a.orch, s)
	return s.LastResult
}

// run checks every few minutes until ctx ends.
func (a *autoUpdater) run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if res := a.tick(ctx); res != "" {
				log.Printf("[auto-update] %s", res)
			}
		}
	}
}

func registerAutoUpdateRoutes(r chi.Router, orch *orchestrator.Orchestrator) {
	// GET /api/v1/system/auto-update
	r.Get("/auto-update", func(w http.ResponseWriter, r *http.Request) {
		RespondJSON(w, http.StatusOK, loadAutoUpdate(r.Context(), orch))
	})

	// PUT /api/v1/system/auto-update {"enabled": bool, "hour": 0-23}
	r.With(RequireAdmin).Put("/auto-update", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Enabled *bool `json:"enabled"`
			Hour    *int  `json:"hour"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
			RespondError(w, http.StatusBadRequest, `body must be {"enabled": true|false, "hour": 0-23}`)
			return
		}
		s := loadAutoUpdate(r.Context(), orch)
		if req.Hour != nil {
			if *req.Hour < 0 || *req.Hour > 23 {
				RespondError(w, http.StatusBadRequest, "hour must be between 0 and 23 (UTC)")
				return
			}
			s.Hour = *req.Hour
		}
		s.Enabled = *req.Enabled
		if err := saveAutoUpdate(r.Context(), orch, s); err != nil {
			RespondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		action := "disable_auto_update"
		if s.Enabled {
			action = "enable_auto_update"
		}
		in := orchestrator.AuditLogInput{
			Action: action, TargetType: "settings", TargetID: "auto_update", TargetName: "Automatic updates",
			IPAddress: extractRequestIP(r), Metadata: map[string]any{"hourUtc": s.Hour},
		}
		if user, ok := GetUserFromContext(r.Context()); ok {
			in.ActorID, in.ActorName, in.ActorEmail = user.ID, user.Name, user.Email
		}
		_, _ = orch.RecordAudit(r.Context(), in)
		RespondJSON(w, http.StatusOK, s)
	})
}
