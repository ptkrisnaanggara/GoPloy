package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ptkrisnaanggara/goploy/internal/events"
	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
	"github.com/ptkrisnaanggara/goploy/internal/store"
	"github.com/ptkrisnaanggara/goploy/internal/store/db"
)

func TestServicePlacementsAPI(t *testing.T) {
	database, err := store.OpenDB(filepath.Join(t.TempDir(), "placements.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := store.Migrate(database); err != nil {
		t.Fatal(err)
	}
	orch := orchestrator.New(database, events.NewBus(), "test-secret")
	router := newTestRouter(t, database, orch)
	ctx := context.Background()

	_, _ = orch.Queries().CreateProject(ctx, db.CreateProjectParams{ID: "prj-pl", Name: "P", Slug: "p", Environment: "production", Status: "healthy", Tags: "[]"})
	for _, id := range []string{"node-a", "node-b"} {
		if _, err := orch.Queries().CreateNode(ctx, db.CreateNodeParams{ID: id, Name: strings.ToUpper(id), IpAddress: "127.0.0.1", Role: "worker", Status: "online"}); err != nil {
			t.Fatal(err)
		}
	}

	do := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	create := func(slug, typ string) string {
		w := do(http.MethodPost, "/api/v1/services", map[string]any{
			"projectId": "prj-pl", "nodeId": "node-a", "name": slug, "slug": slug, "type": typ, "image": "nginx:alpine", "ports": []int{80},
		})
		if w.Code != http.StatusCreated && w.Code != http.StatusOK {
			t.Fatalf("create %s: %d %s", slug, w.Code, w.Body.String())
		}
		var s ServiceResponse
		_ = json.Unmarshal(w.Body.Bytes(), &s)
		return s.ID
	}
	id := create("web", "app")

	var got ServicePlacementsResponse
	w := do(http.MethodGet, "/api/v1/services/"+id+"/placements", nil)
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != http.StatusOK || len(got.Nodes) != 1 || got.Nodes[0].NodeID != "node-a" || !got.Nodes[0].Primary || got.Unsupported != "" {
		t.Fatalf("a new service runs on its primary node: %d %s", w.Code, w.Body.String())
	}

	w = do(http.MethodPut, "/api/v1/services/"+id+"/placements", map[string]any{"nodeIds": []string{"node-a", "node-b"}})
	got = ServicePlacementsResponse{}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != http.StatusOK || len(got.Nodes) != 2 || got.Nodes[1].Name != "NODE-B" || strings.Join(got.Added, ",") != "node-b" {
		t.Fatalf("add node B: %d %s", w.Code, w.Body.String())
	}

	w = do(http.MethodGet, "/api/v1/services/"+id, nil)
	var s ServiceResponse
	_ = json.Unmarshal(w.Body.Bytes(), &s)
	if strings.Join(s.NodeIDs, ",") != "node-a,node-b" {
		t.Fatalf("service detail lists its nodes: %s", w.Body.String())
	}
	w = do(http.MethodGet, "/api/v1/services", nil)
	if !strings.Contains(w.Body.String(), `"nodeIds":["node-a","node-b"]`) {
		t.Fatalf("service list lists its nodes: %s", w.Body.String())
	}

	if w := do(http.MethodPut, "/api/v1/services/"+id+"/placements", map[string]any{"nodeIds": []string{"node-a", "ghost"}}); w.Code != http.StatusNotFound {
		t.Fatalf("unknown node: %d %s", w.Code, w.Body.String())
	}
	if w := do(http.MethodPut, "/api/v1/services/"+id+"/placements", map[string]any{}); w.Code != http.StatusBadRequest {
		t.Fatalf("missing nodeIds: %d %s", w.Code, w.Body.String())
	}

	w = do(http.MethodPut, "/api/v1/services/"+id+"/placements", map[string]any{"nodeIds": []string{}})
	got = ServicePlacementsResponse{}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != http.StatusOK || len(got.Nodes) != 1 || strings.Join(got.Removed, ",") != "node-b" {
		t.Fatalf("an empty list leaves the primary node only: %d %s", w.Code, w.Body.String())
	}

	if _, err := database.ExecContext(ctx, "UPDATE services SET type = 'database' WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if w := do(http.MethodPut, "/api/v1/services/"+id+"/placements", map[string]any{"nodeIds": []string{"node-a", "node-b"}}); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "database") {
		t.Fatalf("a database stays on one node: %d %s", w.Code, w.Body.String())
	}
	w = do(http.MethodGet, "/api/v1/services/"+id+"/placements", nil)
	got = ServicePlacementsResponse{}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got.Unsupported == "" {
		t.Fatalf("the reason is reported: %s", w.Body.String())
	}
}
