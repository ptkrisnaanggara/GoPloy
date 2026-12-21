package orchestrator_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
	"github.com/ptkrisnaanggara/goploy/internal/store/db"
	"github.com/ptkrisnaanggara/goploy/internal/testutil"
	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

type placedNode struct {
	id    string
	tasks chan *goployv1.MasterTask
	sess  *orchestrator.AgentSession
}

// placementRig registers nodes (connected unless listed in offline) and a stateless image
// service whose primary node is the first one.
func placementRig(t *testing.T, ips []string, offline map[int]bool) (*orchestrator.Orchestrator, db.Service, []placedNode) {
	t.Helper()
	orch, _, cleanup := setupTestOrchestrator(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	nodes := make([]placedNode, len(ips))
	for i, ip := range ips {
		id := "node-" + string(rune('a'+i))
		if _, err := testutil.RegisterNode(orch, ctx, &goployv1.RegisterNodeRequest{
			NodeId: id, Name: "Node " + strings.ToUpper(string(rune('a'+i))), IpAddress: ip, PublicIp: ip, Role: "worker",
		}); err != nil {
			t.Fatalf("RegisterNode %s: %v", id, err)
		}
		nodes[i].id = id
		if !offline[i] {
			nodes[i].tasks = make(chan *goployv1.MasterTask, 10)
			nodes[i].sess = orch.RegisterAgentSession(id, nodes[i].tasks)
			t.Cleanup(func() { orch.UnregisterAgentSession(id) })
		}
	}

	srv, err := orch.CreateService(ctx, orchestrator.CreateServiceParams{
		ProjectID: "proj-spread",
		NodeID:    nodes[0].id,
		Name:      "Web",
		Slug:      "web",
		Type:      "app",
		Image:     "nginx:alpine",
		Ports:     []int32{80},
		Domains:   []string{"web.example.com"},
	})
	if err != nil {
		t.Fatalf("CreateService: %v", err)
	}
	ids := make([]string, len(nodes))
	for i, n := range nodes {
		ids[i] = n.id
	}
	if _, _, err := orch.SetServicePlacements(ctx, *srv, ids); err != nil {
		t.Fatalf("SetServicePlacements: %v", err)
	}
	return orch, *srv, nodes
}

func receiveDeploy(t *testing.T, n placedNode) *goployv1.DeployRequest {
	t.Helper()
	select {
	case task := <-n.tasks:
		if d := task.GetDeploy(); d != nil {
			return d
		}
		t.Fatalf("%s: expected a deploy task, got %v", n.id, task.Task)
	case <-time.After(3 * time.Second):
		t.Fatalf("%s: no deploy task arrived", n.id)
	}
	return nil
}

func sendLog(n placedNode, depID, step, msg string, isErr bool) {
	n.sess.HandleResult(&goployv1.AgentTaskResult{
		TaskId: depID,
		NodeId: n.id,
		Result: &goployv1.AgentTaskResult_DeployLog{DeployLog: &goployv1.DeployLogChunk{Step: step, Message: msg, IsError: isErr}},
	})
}

func waitDeployStatus(t *testing.T, orch *orchestrator.Orchestrator, depID string, want ...string) db.Deployment {
	t.Helper()
	var dep db.Deployment
	for i := 0; i < 80; i++ {
		dep, _ = orch.GetDeployment(context.Background(), depID)
		for _, w := range want {
			if dep.Status == w {
				return dep
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("deployment %s: status %q, want one of %v\nlogs:\n%s", depID, dep.Status, want, dep.Logs)
	return dep
}

// waitServiceStatus polls, because the deployment row is written a moment before the service row.
func waitServiceStatus(t *testing.T, orch *orchestrator.Orchestrator, serviceID, want string) {
	t.Helper()
	var got string
	for i := 0; i < 80; i++ {
		s, _ := orch.Queries().GetServiceByID(context.Background(), serviceID)
		if got = s.Status; got == want {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("service status %q, want %q", got, want)
}

func TestPlacementsDeployGoesToEveryNodeAndIsLiveOnlyWhenAllAre(t *testing.T) {
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, nil)
	ctx := context.Background()

	dep, err := orch.TriggerDeploy(ctx, srv.ID)
	if err != nil {
		t.Fatalf("TriggerDeploy: %v", err)
	}
	a, b := receiveDeploy(t, nodes[0]), receiveDeploy(t, nodes[1])
	if a.GetImage() != "nginx:alpine" || b.GetImage() != "nginx:alpine" || a.GetDeploymentId() != dep.ID || b.GetDeploymentId() != dep.ID {
		t.Fatalf("both nodes must get the same release: %v / %v", a, b)
	}
	has := func(list []string, d string) bool {
		for _, x := range list {
			if x == d {
				return true
			}
		}
		return false
	}
	if !has(a.Domains, "web.example.com") || !has(b.Domains, "web.example.com") {
		t.Fatalf("both nodes route the service's domain: %v / %v", a.Domains, b.Domains)
	}
	if !has(a.Domains, "web-203-0-113-10.sslip.io") || has(a.Domains, "web-203-0-113-20.sslip.io") {
		t.Fatalf("primary gets its own sslip.io name only: %v", a.Domains)
	}
	if !has(b.Domains, "web-203-0-113-20.sslip.io") || has(b.Domains, "web-203-0-113-10.sslip.io") {
		t.Fatalf("extra node gets its own sslip.io name only: %v", b.Domains)
	}

	sendLog(nodes[0], dep.ID, "Deploy", "container started", false)
	sendLog(nodes[0], dep.ID, "Live", "Service web is live", false)
	time.Sleep(150 * time.Millisecond)
	if got, _ := orch.GetDeployment(ctx, dep.ID); got.Status == "live" {
		t.Fatalf("one node of two went live; the deployment must not be live yet")
	}

	sendLog(nodes[1], dep.ID, "Live", "Service web is live", false)
	got := waitDeployStatus(t, orch, dep.ID, "live")
	if !strings.Contains(got.Logs, "[Node A]") || !strings.Contains(got.Logs, "[Node B]") {
		t.Fatalf("log lines name their node:\n%s", got.Logs)
	}
	waitServiceStatus(t, orch, srv.ID, "healthy")
}

func TestPlacementsOneFailedNodeFailsTheDeploy(t *testing.T) {
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, nil)
	ctx := context.Background()
	if err := orch.Queries().UpdateServiceStatus(ctx, db.UpdateServiceStatusParams{ID: srv.ID, Status: "healthy"}); err != nil {
		t.Fatal(err)
	}
	_, _ = orch.DB().ExecContext(ctx, "UPDATE services SET auto_rollback_enabled = 0 WHERE id = ?", srv.ID)

	dep, err := orch.TriggerDeploy(ctx, srv.ID)
	if err != nil {
		t.Fatalf("TriggerDeploy: %v", err)
	}
	receiveDeploy(t, nodes[0])
	receiveDeploy(t, nodes[1])

	sendLog(nodes[1], dep.ID, "Health check", "Health check FAILED: container exited", true)
	sendLog(nodes[0], dep.ID, "Live", "Service web is live", false)
	got := waitDeployStatus(t, orch, dep.ID, "failed")
	if !strings.Contains(got.Logs, "[Node B] Health check FAILED") {
		t.Fatalf("the failure names its node:\n%s", got.Logs)
	}
	waitServiceStatus(t, orch, srv.ID, "error")
}

func TestPlacementsDisconnectedExtraNodeIsSkipped(t *testing.T) {
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, map[int]bool{1: true})
	ctx := context.Background()

	dep, err := orch.TriggerDeploy(ctx, srv.ID)
	if err != nil {
		t.Fatalf("TriggerDeploy: %v", err)
	}
	receiveDeploy(t, nodes[0])
	sendLog(nodes[0], dep.ID, "Live", "Service web is live", false)
	got := waitDeployStatus(t, orch, dep.ID, "live")
	if !strings.Contains(got.Logs, "[Node B] Skipped") {
		t.Fatalf("the skipped node is named in the log:\n%s", got.Logs)
	}
}

func TestSetServicePlacementsRules(t *testing.T) {
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20", "203.0.113.30"}, nil)
	ctx := context.Background()

	if ids := orch.ServiceNodeIDs(ctx, srv); strings.Join(ids, ",") != "node-a,node-b,node-c" {
		t.Fatalf("primary first, then extras: %v", ids)
	}

	// Dropping the primary from the list keeps it; removing C reports it.
	added, removed, err := orch.SetServicePlacements(ctx, srv, []string{nodes[1].id, nodes[1].id})
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 0 || strings.Join(removed, ",") != "node-c" {
		t.Fatalf("added %v removed %v", added, removed)
	}
	if ids := orch.ServiceNodeIDs(ctx, srv); strings.Join(ids, ",") != "node-a,node-b" {
		t.Fatalf("after change: %v", ids)
	}

	if _, _, err := orch.SetServicePlacements(ctx, srv, []string{"node-a", "ghost"}); !errors.Is(err, orchestrator.ErrPlacementNodeNotFound) {
		t.Fatalf("unknown node: %v", err)
	}

	srv.Type = "database"
	if _, _, err := orch.SetServicePlacements(ctx, srv, []string{"node-a", "node-b"}); err == nil {
		t.Fatalf("a database cannot be spread over nodes")
	}
	if _, _, err := orch.SetServicePlacements(ctx, srv, []string{"node-a"}); err != nil {
		t.Fatalf("a database may still be set to its primary node alone: %v", err)
	}
	srv.Type = "app"
	srv.Volumes = `[{"name":"data","mountPath":"/data"}]`
	if _, _, err := orch.SetServicePlacements(ctx, srv, []string{"node-a", "node-b"}); err == nil {
		t.Fatalf("a service with volumes cannot be spread over nodes")
	}
}

func TestPlacementsKeepServiceHealthyWhileAnotherNodeIsOnline(t *testing.T) {
	orch, srv, _ := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, nil)
	ctx := context.Background()
	if err := orch.Queries().UpdateServiceStatus(ctx, db.UpdateServiceStatusParams{ID: srv.ID, Status: "healthy"}); err != nil {
		t.Fatal(err)
	}
	_, _ = orch.DB().ExecContext(ctx, "UPDATE nodes SET status = 'offline' WHERE id = 'node-a'")
	_, _ = orch.DB().ExecContext(ctx, "UPDATE nodes SET status = 'online' WHERE id = 'node-b'")

	if hit, err := orch.Queries().MarkServicesUnhealthyByNode(ctx, "node-a"); err != nil || len(hit) != 0 {
		t.Fatalf("node B still serves it: %v %v", hit, err)
	}
	if hit, err := orch.Queries().MarkServicesUnhealthyForOfflineNodes(ctx); err != nil || len(hit) != 0 {
		t.Fatalf("node B still serves it: %v %v", hit, err)
	}

	_, _ = orch.DB().ExecContext(ctx, "UPDATE nodes SET status = 'offline' WHERE id = 'node-b'")
	if hit, err := orch.Queries().MarkServicesUnhealthyForOfflineNodes(ctx); err != nil || len(hit) != 1 {
		t.Fatalf("every node is down, so the service is unhealthy: %v %v", hit, err)
	}
}

func TestPlaceholderSyncIncludesServicesPlacedOnTheNode(t *testing.T) {
	orch, _, _ := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, nil)
	payload, err := orch.PlaceholderSync(context.Background(), "node-b")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(payload.Domains, ",")
	if !strings.Contains(joined, "web.example.com") || !strings.Contains(joined, "web-203-0-113-20.sslip.io") {
		t.Fatalf("node B answers for the service it also runs: %v", payload.Domains)
	}
}
