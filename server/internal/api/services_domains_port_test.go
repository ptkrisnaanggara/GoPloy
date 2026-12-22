package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ptkrisnaanggara/goploy/internal/events"
	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
	"github.com/ptkrisnaanggara/goploy/internal/store"
	"github.com/ptkrisnaanggara/goploy/internal/store/db"
	"github.com/ptkrisnaanggara/goploy/internal/testutil"
	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

func TestDomainWithoutPortRoutesToTheServicePort(t *testing.T) {
	dbConn, err := store.OpenDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer dbConn.Close()
	if err := store.Migrate(dbConn); err != nil {
		t.Fatal(err)
	}
	orch := orchestrator.New(dbConn, events.NewBus(), "test-secret")
	router := newTestRouter(t, dbConn, orch)
	ctx := context.Background()
	_, _ = testutil.RegisterNode(orch, ctx, &goployv1.RegisterNodeRequest{NodeId: "node-port", Name: "node-port", IpAddress: "10.0.0.52"})
	tasks := make(chan *goployv1.MasterTask, 10)
	sess := orch.RegisterAgentSession("node-port", tasks)
	defer orch.UnregisterAgentSession("node-port")
	routes := make(chan string, 10)
	go func() {
		for task := range tasks {
			if ca := task.GetContainerAction(); ca != nil {
				if raw, ok := strings.CutPrefix(ca.GetAction(), "sync-routes:"); ok {
					routes <- raw
				}
				sess.HandleResult(&goployv1.AgentTaskResult{TaskId: task.GetTaskId(), Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{Success: true},
				}})
			}
		}
	}()
	defer close(tasks)

	srv, err := orch.CreateService(ctx, orchestrator.CreateServiceParams{
		ProjectID: "proj-port", NodeID: "node-port", Name: "Port App", Slug: "port-app",
		Type: "app", Image: "nginx:alpine", Ports: []int32{8080}, Domains: []string{"first.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = orch.Queries().UpdateServiceStatus(ctx, db.UpdateServiceStatusParams{ID: srv.ID, Status: "healthy"})

	wantPort := func(step string, want int) {
		t.Helper()
		select {
		case raw := <-routes:
			var p struct {
				TargetPort int `json:"targetPort"`
			}
			if err := json.Unmarshal([]byte(raw), &p); err != nil {
				t.Fatal(err)
			}
			if p.TargetPort != want {
				t.Fatalf("%s: routed to port %d, want %d", step, p.TargetPort, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%s: no sync-routes action", step)
		}
	}
	call := func(method, path, body string, code int) {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1/services/"+srv.ID+path, strings.NewReader(body)))
		if rec.Code != code {
			t.Fatalf("%s %s: got %d: %s", method, path, rec.Code, rec.Body.String())
		}
	}

	if err := orch.SyncServiceRoutes(ctx, srv.ID); err != nil {
		t.Fatal(err)
	}
	wantPort("domain given at creation", 8080)
	call(http.MethodPost, "/domains", `{"domain":"second.example.com"}`, http.StatusCreated)
	wantPort("domain added", 8080)
	call(http.MethodPatch, "", `{"domains":[{"domain":"first.example.com","port":0,"isPrimary":true}]}`, http.StatusOK)
	wantPort("domains saved from settings", 8080)
	call(http.MethodPatch, "", `{"domains":[{"domain":"first.example.com","port":3000,"isPrimary":true}]}`, http.StatusOK)
	wantPort("port chosen for the domain", 3000)
}
