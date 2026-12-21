package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ptkrisnaanggara/goploy/internal/events"
	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
	"github.com/ptkrisnaanggara/goploy/internal/store"
	"github.com/ptkrisnaanggara/goploy/internal/testutil"
	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

func TestPruneActionCarriesTheOptions(t *testing.T) {
	if got := pruneAction(true, false); got != `prune:{"all":false,"buildCache":true}` {
		t.Fatalf("got %s", got)
	}
	if got := pruneAction(false, true); got != `prune:{"all":true,"buildCache":false}` {
		t.Fatalf("got %s", got)
	}
}

func newPruneNode(t *testing.T, nodeID string, reply func(action string) (bool, string)) http.Handler {
	t.Helper()
	dbConn, err := store.OpenDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dbConn.Close() })
	if err := store.Migrate(dbConn); err != nil {
		t.Fatal(err)
	}
	orch := orchestrator.New(dbConn, events.NewBus(), "test-secret")
	router := newTestRouter(t, dbConn, orch)
	_, _ = testutil.RegisterNode(orch, context.Background(), &goployv1.RegisterNodeRequest{NodeId: nodeID, Name: nodeID, IpAddress: "10.0.0.80"})

	tasks := make(chan *goployv1.MasterTask, 2)
	sess := orch.RegisterAgentSession(nodeID, tasks)
	t.Cleanup(func() { orch.UnregisterAgentSession(nodeID); close(tasks) })
	go func() {
		for task := range tasks {
			ok, msg := reply(task.GetContainerAction().GetAction())
			sess.HandleResult(&goployv1.AgentTaskResult{
				TaskId: task.GetTaskId(),
				Result: &goployv1.AgentTaskResult_ContainerActionResult{ContainerActionResult: &goployv1.ContainerActionResponse{Success: ok, Message: msg}},
			})
		}
	}()
	return router
}

func TestPruneReportsWhatTheAgentRemoved(t *testing.T) {
	var seen string
	router := newPruneNode(t, "node-prune", func(action string) (bool, string) {
		seen = action
		return true, `{"imagesDeleted":3,"imagesBytes":1000,"buildCacheDeleted":2,"buildCacheDeletedBytes":500,"spaceReclaimedBytes":1500}`
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/nodes/node-prune/prune", strings.NewReader(`{}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var out PruneNodeDiskResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.SpaceReclaimedBytes != 1500 || out.ImagesDeleted != 3 || out.BuildCacheDeletedBytes != 500 {
		t.Fatalf("numbers must be the agent's: %+v", out)
	}
	// No retention policy stored yet: the default policy prunes build cache.
	if seen != `prune:{"all":false,"buildCache":true}` {
		t.Fatalf("agent was asked %q", seen)
	}
}

func TestPruneFailureFromTheAgentIsAFailure(t *testing.T) {
	router := newPruneNode(t, "node-prune2", func(string) (bool, string) { return false, "disk is on fire" })
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/nodes/node-prune2/prune", strings.NewReader(`{}`)))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "disk is on fire") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

// An agent that does not know the action answers with text, not a report.
func TestPruneFromAnAgentWithoutTheActionIsAFailure(t *testing.T) {
	router := newPruneNode(t, "node-prune3", func(string) (bool, string) { return true, "ok" })
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/nodes/node-prune3/prune", strings.NewReader(`{}`)))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}
