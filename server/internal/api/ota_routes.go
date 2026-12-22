package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ptkrisnaanggara/goploy/internal/buildinfo"
	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
)

// otaCluster is the real cluster behind the coordinator.
type otaCluster struct{ orch *orchestrator.Orchestrator }

func (c otaCluster) Nodes(ctx context.Context) ([]otaNodeInfo, error) {
	nodes, err := c.orch.Queries().ListNodes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]otaNodeInfo, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, otaNodeInfo{
			ID: n.ID, Name: n.Name, Commit: n.AgentCommit, Channel: n.AgentChannel,
			Master:    n.Role == "master" || n.Role == "leader",
			Connected: c.orch.GetAgentSession(n.ID) != nil,
		})
	}
	return out, nil
}

func (c otaCluster) Dispatch(ctx context.Context, nodeID, containerID, action string) (string, error) {
	return c.orch.DispatchContainerActionWithResult(ctx, nodeID, containerID, action, 60*time.Second)
}

// otaDataDir is where a run is kept so the restarted server can pick it up; empty when the server
// has no database file (tests, in-memory runs).
func otaDataDir() string {
	p := os.Getenv("GOPLOY_DB_PATH")
	if p == "" || p == ":memory:" {
		return ""
	}
	return filepath.Dir(p)
}

func registerOTARoutes(r chi.Router, orch *orchestrator.Orchestrator) {
	coord := newOTACoordinator(otaCluster{orch}, otaDataDir())
	coord.Resume(context.Background())

	registerAutoUpdateRoutes(r, orch)
	// Only a server with a database file runs the schedule; tests and in-memory runs do not.
	if otaDataDir() != "" {
		go newAutoUpdater(orch, coord).run(context.Background(), 5*time.Minute)
	}

	registerChannelRoutes(r, orch, coord)

	// GET /api/v1/system/ota: the latest run, or null.
	r.Get("/ota", func(w http.ResponseWriter, r *http.Request) {
		RespondJSON(w, http.StatusOK, map[string]any{"run": coord.Current()})
	})

	// POST /api/v1/system/ota: update the cluster to the head of main, workers first, master last.
	r.With(RequireAdmin).Post("/ota", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			NodeIDs []string `json:"nodeIds"` // update only these nodes; empty means every node
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if cur := coord.Current(); cur != nil && cur.State == "running" {
			RespondJSON(w, http.StatusConflict, map[string]any{"error": "an update is already running", "status": http.StatusConflict, "code": "update_running"})
			return
		}
		if refuseUpdateWhileDeploying(w, r, orch, nil, forceRequested(r)) {
			return
		}
		run, refusal := startClusterUpdate(r.Context(), orch, coord, req.NodeIDs, extractRequestIP(r), "")
		if refusal != nil {
			refusal.respond(w)
			return
		}
		RespondJSON(w, http.StatusAccepted, map[string]any{"run": run})
	})
}

// updateRefusal is why a cluster update did not start; nothing was touched.
type updateRefusal struct {
	Status int
	Code   string
	Msg    string
	Extra  map[string]any
}

func (u *updateRefusal) respond(w http.ResponseWriter) {
	if u.Code == "" && u.Extra == nil {
		RespondError(w, u.Status, u.Msg)
		return
	}
	body := map[string]any{"error": u.Msg, "status": u.Status}
	if u.Code != "" {
		body["code"] = u.Code
	}
	for k, v := range u.Extra {
		body[k] = v
	}
	RespondJSON(w, u.Status, body)
}

// startClusterUpdate moves nodeIDs (every node when empty) to the latest release, or to the head
// of main on nightly: preflight, a snapshot, then workers one at a time and the master last. trigger
// is "" for an operator's request and "auto" for the scheduled update.
func startClusterUpdate(ctx context.Context, orch *orchestrator.Orchestrator, coord *otaCoordinator, nodeIDs []string, ip, trigger string) (*OTARun, *updateRefusal) {
	target, tag := "", ""
	if buildinfo.Channel == "stable" {
		tag, target = latestReleaseTarget(ctx)
		if target == "" {
			return nil, &updateRefusal{Status: http.StatusBadGateway, Msg: "could not read the latest release from GitHub"}
		}
	} else if target = mainHead(ctx); target == "" {
		return nil, &updateRefusal{Status: http.StatusBadGateway, Msg: "could not read the latest commit on main from GitHub"}
	}
	pending, err := coord.Pending(ctx, target, buildinfo.Commit, nodeIDs)
	if err != nil {
		return nil, &updateRefusal{Status: http.StatusInternalServerError, Msg: err.Error()}
	}
	if len(nodeIDs) > 0 && len(selectNodes(allNodes(ctx, coord), nodeIDs)) == 0 {
		return nil, &updateRefusal{Status: http.StatusBadRequest, Msg: "none of the selected nodes exist"}
	}
	if len(pending) == 0 {
		return nil, &updateRefusal{Status: http.StatusConflict, Code: "up_to_date", Msg: "every node already runs " + short(target)}
	}
	if failures, err := coord.Preflight(ctx, nodeIDs); err != nil {
		return nil, &updateRefusal{Status: http.StatusInternalServerError, Msg: err.Error()}
	} else if len(failures) > 0 {
		return nil, &updateRefusal{
			Status: http.StatusConflict,
			Code:   "preflight_failed",
			Msg:    "Not started, nothing was touched. " + describeFailures(failures),
			Extra:  map[string]any{"failures": failures},
		}
	}

	snapshotID := ""
	if snap, err := ExecuteSnapshot(ctx, orch); err == nil && snap != nil {
		snapshotID = snap.ID
	}
	if dbConn := orch.DB(); dbConn != nil {
		_, _ = dbConn.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE);")
	}
	meta := map[string]any{"mode": "ota", "target": target, "tag": tag, "snapshotId": snapshotID}
	audit := orchestrator.AuditLogInput{
		Action: "system_update", TargetType: "cluster", TargetID: "all", TargetName: "GoPloy cluster",
		IPAddress: ip, Metadata: meta,
	}
	if trigger == "auto" {
		meta["trigger"] = "auto"
		audit.ActorName = "Automatic update"
	}
	_, _ = orch.RecordAudit(ctx, audit)

	run, err := coord.StartRelease(ctx, tag, target, snapshotID, buildinfo.Commit, nodeIDs)
	if err != nil {
		return nil, &updateRefusal{Status: http.StatusConflict, Msg: err.Error()}
	}
	return run, nil
}

func allNodes(ctx context.Context, c *otaCoordinator) []otaNodeInfo {
	nodes, _ := c.host.Nodes(ctx)
	return nodes
}

func describeFailures(failures []PreflightFailure) string {
	parts := make([]string, 0, len(failures))
	for _, f := range failures {
		parts = append(parts, f.Name+": "+f.Reason)
	}
	return strings.Join(parts, "; ")
}
