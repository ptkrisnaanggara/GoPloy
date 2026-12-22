package api

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ptkrisnaanggara/goploy/internal/events"
	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
	"github.com/ptkrisnaanggara/goploy/internal/store"
)

func autoUpdateOrch(t *testing.T) *orchestrator.Orchestrator {
	t.Helper()
	database, err := store.OpenDB(filepath.Join(t.TempDir(), "auto.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := store.Migrate(database); err != nil {
		t.Fatal(err)
	}
	return orchestrator.New(database, events.NewBus(), "test")
}

func TestAutoUpdateDue(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 22, h, 10, 0, 0, time.UTC) }
	s := AutoUpdateSettings{Enabled: true, Hour: 3}
	if !autoUpdateDue(s, at(3)) {
		t.Fatal("due in its hour")
	}
	if autoUpdateDue(s, at(4)) {
		t.Fatal("not due outside its hour")
	}
	if autoUpdateDue(AutoUpdateSettings{Hour: 3}, at(3)) {
		t.Fatal("never due when disabled")
	}
	s.LastAttemptAt = at(3).Add(-5 * time.Minute).Format(time.RFC3339)
	if autoUpdateDue(s, at(3)) {
		t.Fatal("one attempt per day")
	}
	s.LastAttemptAt = at(3).Add(-24 * time.Hour).Format(time.RFC3339)
	if !autoUpdateDue(s, at(3)) {
		t.Fatal("due again the next day")
	}
}

type fakeUpdate struct {
	running bool
	deploys int
	version SystemVersionResponse
	refuse  *updateRefusal
	starts  int
}

func (f *fakeUpdate) updater(orch *orchestrator.Orchestrator, now time.Time) *autoUpdater {
	return &autoUpdater{
		orch:          orch,
		now:           func() time.Time { return now },
		updateRunning: func() bool { return f.running },
		activeDeploys: func(context.Context) (int, error) { return f.deploys, nil },
		checkVersion:  func(context.Context) SystemVersionResponse { return f.version },
		start: func(context.Context) (*OTARun, *updateRefusal) {
			f.starts++
			if f.refuse != nil {
				return nil, f.refuse
			}
			return &OTARun{State: "running"}, nil
		},
	}
}

func TestAutoUpdateTick(t *testing.T) {
	ctx := context.Background()
	orch := autoUpdateOrch(t)
	now := time.Date(2026, 12, 22, 3, 5, 0, 0, time.UTC)
	newer := SystemVersionResponse{CurrentVersion: "v0.1.0", LatestVersion: "v0.1.1", UpdateAvailable: true, UpdateStatus: updateAvailable}

	// Off: nothing happens, whatever the hour.
	f := &fakeUpdate{version: newer}
	if res := f.updater(orch, now).tick(ctx); res != "" || f.starts != 0 {
		t.Fatalf("disabled must do nothing: %q", res)
	}

	_ = saveAutoUpdate(ctx, orch, AutoUpdateSettings{Enabled: true, Hour: 3})

	// A deployment is running: wait, and do not use up today's attempt.
	f = &fakeUpdate{version: newer, deploys: 2}
	if res := f.updater(orch, now).tick(ctx); !strings.Contains(res, "2 deployment(s)") || f.starts != 0 {
		t.Fatalf("must wait for deployments: %q", res)
	}
	if loadAutoUpdate(ctx, orch).LastAttemptAt != "" {
		t.Fatal("waiting must not count as the attempt")
	}

	// Free: it updates, once.
	f = &fakeUpdate{version: newer}
	res := f.updater(orch, now.Add(5*time.Minute)).tick(ctx)
	if f.starts != 1 || !strings.Contains(res, "v0.1.1") {
		t.Fatalf("must start the update: %q starts=%d", res, f.starts)
	}
	if got := loadAutoUpdate(ctx, orch); got.LastAttemptAt == "" || !strings.Contains(got.LastResult, "Started") {
		t.Fatalf("attempt not recorded: %+v", got)
	}

	// The restarted master (same hour) must not start it again.
	f = &fakeUpdate{version: newer}
	if res := f.updater(orch, now.Add(20*time.Minute)).tick(ctx); res != "" || f.starts != 0 {
		t.Fatalf("second attempt the same day: %q", res)
	}

	// Next day, already up to date: recorded, nothing started.
	f = &fakeUpdate{version: SystemVersionResponse{CurrentVersion: "v0.1.1", UpdateStatus: updateUpToDate}}
	if res := f.updater(orch, now.Add(24*time.Hour)).tick(ctx); !strings.Contains(res, "Up to date") || f.starts != 0 {
		t.Fatalf("up to date: %q", res)
	}

	// A refused update says why.
	f = &fakeUpdate{version: newer, refuse: &updateRefusal{Msg: "Not started, nothing was touched. node-2: disk full"}}
	if res := f.updater(orch, now.Add(48*time.Hour)).tick(ctx); !strings.Contains(res, "disk full") {
		t.Fatalf("refusal must be reported: %q", res)
	}
}

