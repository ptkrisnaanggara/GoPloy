package orchestrator_test

import (
	"context"
	"testing"

	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
	"github.com/ptkrisnaanggara/goploy/internal/store/db"
	"github.com/ptkrisnaanggara/goploy/internal/testutil"
	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

func setupInterrupted(t *testing.T, status string) (*orchestrator.Orchestrator, *db.Service, string, func()) {
	t.Helper()
	orch, _, cleanup := setupTestOrchestrator(t)
	ctx := context.Background()
	if _, err := testutil.RegisterNode(orch, ctx, &goployv1.RegisterNodeRequest{NodeId: "worker-1", Name: "w", IpAddress: "10.0.0.2", Role: "worker"}); err != nil {
		t.Fatal(err)
	}
	srv, err := orch.CreateService(ctx, orchestrator.CreateServiceParams{
		ProjectID: "proj-x", NodeID: "worker-1", Name: "Web", Slug: "web", Type: "app", Branch: "main", Ports: []int32{8080},
	})
	if err != nil {
		t.Fatal(err)
	}
	depID := "dep-interrupted"
	if _, err := orch.Queries().CreateDeployment(ctx, db.CreateDeploymentParams{
		ID: depID, ServiceID: srv.ID, Status: status, Steps: "[]",
	}); err != nil {
		t.Fatal(err)
	}
	return orch, srv, depID, cleanup
}

func heartbeat(t *testing.T, orch *orchestrator.Orchestrator, active []string, cs ...*goployv1.DeploymentContainerState) {
	t.Helper()
	if _, err := orch.Heartbeat(context.Background(), &goployv1.HeartbeatRequest{
		NodeId: "worker-1", ReportsDeployments: true, ActiveDeploymentIds: active, DeploymentContainers: cs,
	}); err != nil {
		t.Fatal(err)
	}
}

func status(t *testing.T, orch *orchestrator.Orchestrator, depID string) string {
	t.Helper()
	d, err := orch.Queries().GetDeploymentByID(context.Background(), depID)
	if err != nil {
		t.Fatal(err)
	}
	return d.Status
}

func container(state, health string, routed bool) *goployv1.DeploymentContainerState {
	return &goployv1.DeploymentContainerState{DeploymentId: "dep-interrupted", ContainerName: "goploy-app-web-x", State: state, Health: health, Routed: routed}
}

func TestReconcile_InterruptedDeploymentBecomesLive(t *testing.T) {
	orch, srv, depID, cleanup := setupInterrupted(t, "deploying")
	defer cleanup()

	for i := 0; i < 2; i++ {
		heartbeat(t, orch, nil, container("running", "healthy", true))
		if got := status(t, orch, depID); got != "deploying" {
			t.Fatalf("heartbeat %d: resolved too early: %s", i+1, got)
		}
	}
	heartbeat(t, orch, nil, container("running", "healthy", true))
	if got := status(t, orch, depID); got != "live" {
		t.Fatalf("expected live, got %s", got)
	}
	s, _ := orch.Queries().GetServiceByID(context.Background(), srv.ID)
	if s.Status != "healthy" {
		t.Fatalf("service status = %s, want healthy", s.Status)
	}
}

func TestReconcile_InterruptedDeploymentFails(t *testing.T) {
	orch, _, depID, cleanup := setupInterrupted(t, "building")
	defer cleanup()
	for i := 0; i < 3; i++ {
		heartbeat(t, orch, nil) // the agent restarted: no executor, no containers
	}
	if got := status(t, orch, depID); got != "failed" {
		t.Fatalf("expected failed, got %s", got)
	}
}

func TestReconcile_NeverTouchesActiveDeployment(t *testing.T) {
	orch, _, depID, cleanup := setupInterrupted(t, "building")
	defer cleanup()
	for i := 0; i < 10; i++ {
		heartbeat(t, orch, []string{depID})
	}
	if got := status(t, orch, depID); got != "building" {
		t.Fatalf("a deployment the agent still runs must stay %q, got %s", "building", got)
	}
}

func TestReconcile_OldAgentIsNeverReconciled(t *testing.T) {
	orch, _, depID, cleanup := setupInterrupted(t, "building")
	defer cleanup()
	for i := 0; i < 10; i++ {
		// reports_deployments is false: an agent that predates this field.
		if _, err := orch.Heartbeat(context.Background(), &goployv1.HeartbeatRequest{NodeId: "worker-1"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := status(t, orch, depID); got != "building" {
		t.Fatalf("old agents must not be reconciled, got %s", got)
	}
}

func nodeBeat(t *testing.T, orch *orchestrator.Orchestrator, nodeID string, active []string, cs ...*goployv1.DeploymentContainerState) {
	t.Helper()
	if _, err := orch.Heartbeat(context.Background(), &goployv1.HeartbeatRequest{
		NodeId: nodeID, ReportsDeployments: true, ActiveDeploymentIds: active, DeploymentContainers: cs,
	}); err != nil {
		t.Fatal(err)
	}
}

func runningOn(depID string) *goployv1.DeploymentContainerState {
	return &goployv1.DeploymentContainerState{DeploymentId: depID, ContainerName: "goploy-app-web-x", State: "running", Health: "healthy", Routed: true}
}

func releasedNodes(t *testing.T, orch *orchestrator.Orchestrator, depID string) int {
	t.Helper()
	var n int
	if err := orch.DB().QueryRow("SELECT COUNT(*) FROM service_node_releases WHERE deployment_id = ?", depID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestReconcile_FinishedPrimaryDoesNotEndADeployOtherNodesStillRun(t *testing.T) {
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, nil)
	dep, err := orch.TriggerDeploy(context.Background(), srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	receiveDeploy(t, nodes[0])
	receiveDeploy(t, nodes[1])

	sendLog(nodes[1], dep.ID, "Build", "building", false)
	sendLog(nodes[0], dep.ID, "Live", "live", false)
	for i := 0; i < 6; i++ {
		nodeBeat(t, orch, nodes[0].id, nil, runningOn(dep.ID))
		nodeBeat(t, orch, nodes[1].id, []string{dep.ID})
	}
	if got := status(t, orch, dep.ID); got != "building" && got != "deploying" {
		t.Fatalf("status = %s while node-b still builds", got)
	}

	sendLog(nodes[1], dep.ID, "Live", "live", false)
	waitDeployStatus(t, orch, dep.ID, "live")
	if n := releasedNodes(t, orch, dep.ID); n != 2 {
		t.Fatalf("%d nodes recorded as released, want 2", n)
	}
}

func TestReconcile_InterruptedNodeEndsOnlyItsPartOfTheDeploy(t *testing.T) {
	for _, tc := range []struct {
		name string
		lost int // the node whose agent restarted and will never send its result
		cs   func(depID string) []*goployv1.DeploymentContainerState
		want []string
	}{
		{"extra node came up", 1, func(d string) []*goployv1.DeploymentContainerState {
			return []*goployv1.DeploymentContainerState{runningOn(d)}
		}, []string{"live"}},
		{"primary came up", 0, func(d string) []*goployv1.DeploymentContainerState {
			return []*goployv1.DeploymentContainerState{runningOn(d)}
		}, []string{"live"}},
		{"extra node has nothing", 1, func(string) []*goployv1.DeploymentContainerState { return nil }, []string{"failed", "failed_rolled_back"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, nil)
			dep, err := orch.TriggerDeploy(context.Background(), srv.ID)
			if err != nil {
				t.Fatal(err)
			}
			receiveDeploy(t, nodes[0])
			receiveDeploy(t, nodes[1])
			lost, other := nodes[tc.lost], nodes[1-tc.lost]
			sendLog(lost, dep.ID, "Build", "building", false)
			for i := 0; i < 4; i++ {
				nodeBeat(t, orch, lost.id, nil, tc.cs(dep.ID)...)
				nodeBeat(t, orch, other.id, []string{dep.ID})
			}
			if got := releasedNodes(t, orch, dep.ID); tc.want[0] == "live" && got != 1 {
				t.Fatalf("%d nodes recorded as released before the other finished, want 1", got)
			}
			sendLog(other, dep.ID, "Live", "live", false)
			waitDeployStatus(t, orch, dep.ID, tc.want...)
		})
	}
}

// After a master restart no pipeline is waiting for the nodes, only their heartbeats are left.
func TestReconcile_WithoutAPipelineWaitsForEveryConnectedNode(t *testing.T) {
	for _, tc := range []struct {
		name    string
		offline map[int]bool
		second  bool // node-b has the release running
		want    string
		nodes   int
	}{
		{"both live", nil, true, "live", 2},
		{"one failed", nil, false, "failed", 1},
		{"extra offline", map[int]bool{1: true}, false, "live", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, tc.offline)
			depID := "dep-interrupted"
			if _, err := orch.Queries().CreateDeployment(context.Background(), db.CreateDeploymentParams{
				ID: depID, ServiceID: srv.ID, Status: "building", Steps: "[]",
			}); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 4; i++ {
				nodeBeat(t, orch, nodes[0].id, nil, runningOn(depID))
				if !tc.offline[1] {
					nodeBeat(t, orch, nodes[1].id, []string{depID})
				}
			}
			if !tc.offline[1] {
				if got := status(t, orch, depID); got != "building" {
					t.Fatalf("status = %s while node-b still builds", got)
				}
				for i := 0; i < 3; i++ {
					if tc.second {
						nodeBeat(t, orch, nodes[1].id, nil, runningOn(depID))
					} else {
						nodeBeat(t, orch, nodes[1].id, nil)
					}
				}
			}
			if got := status(t, orch, depID); got != tc.want {
				t.Fatalf("status = %s, want %s", got, tc.want)
			}
			if n := releasedNodes(t, orch, depID); n != tc.nodes {
				t.Fatalf("%d nodes recorded as released, want %d", n, tc.nodes)
			}
		})
	}
}

// A node that was offline when the deploy started takes no part in it when it comes back.
func TestReconcile_SkippedNodeComingBackLeavesTheDeployAlone(t *testing.T) {
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, map[int]bool{1: true})
	dep, err := orch.TriggerDeploy(context.Background(), srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	receiveDeploy(t, nodes[0])
	sendLog(nodes[0], dep.ID, "Build", "building", false)
	for i := 0; i < 5; i++ {
		nodeBeat(t, orch, nodes[0].id, []string{dep.ID})
		nodeBeat(t, orch, nodes[1].id, nil)
	}
	if got := status(t, orch, dep.ID); got != "building" {
		t.Fatalf("status = %s, want building", got)
	}
	sendLog(nodes[0], dep.ID, "Live", "live", false)
	waitDeployStatus(t, orch, dep.ID, "live")
}
