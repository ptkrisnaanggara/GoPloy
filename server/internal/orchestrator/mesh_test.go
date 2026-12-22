package orchestrator_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

func meshKey(c byte) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(string(c), 32)))
}

func meshBeat(t *testing.T, orch *orchestrator.Orchestrator, nodeID, key string) *goployv1.MeshConfig {
	t.Helper()
	resp, err := orch.Heartbeat(context.Background(), &goployv1.HeartbeatRequest{
		NodeId: nodeID, MeshPublicKey: key, MeshListenPort: 51820, Timestamp: time.Now().Unix(),
	})
	if err != nil {
		t.Fatalf("Heartbeat %s: %v", nodeID, err)
	}
	return resp.GetMesh()
}

func peerIDs(cfg *goployv1.MeshConfig) []string {
	var out []string
	for _, p := range cfg.GetPeers() {
		out = append(out, p.GetNodeId())
	}
	return out
}

func TestMeshHeartbeatGivesAddressesAndListsOnlinePeers(t *testing.T) {
	orch, _, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20", "203.0.113.30"}, nil)

	meshBeat(t, orch, nodes[0].id, meshKey('a'))
	meshBeat(t, orch, nodes[1].id, meshKey('b'))
	meshBeat(t, orch, nodes[2].id, meshKey('c'))

	a := meshBeat(t, orch, nodes[0].id, meshKey('a'))
	if a.GetAddress() != "10.88.0.1/16" {
		t.Fatalf("first node address = %q", a.GetAddress())
	}
	if got := strings.Join(peerIDs(a), ","); got != "node-b,node-c" {
		t.Fatalf("peers of node-a = %s", got)
	}
	b := a.GetPeers()[0]
	if b.GetPublicKey() != meshKey('b') || b.GetEndpoint() != "203.0.113.20:51820" || b.GetMeshIp() != "10.88.0.2" {
		t.Fatalf("peer node-b = %+v", b)
	}
	if c := meshBeat(t, orch, nodes[2].id, meshKey('c')); c.GetAddress() != "10.88.0.3/16" {
		t.Fatalf("a node keeps its address across heartbeats, got %q", c.GetAddress())
	}

	// A new key replaces the old one, under the same address.
	meshBeat(t, orch, nodes[1].id, meshKey('B'))
	if p := meshBeat(t, orch, nodes[0].id, meshKey('a')).GetPeers()[0]; p.GetPublicKey() != meshKey('B') || p.GetMeshIp() != "10.88.0.2" {
		t.Fatalf("rekeyed peer = %+v", p)
	}

	// An offline node is not a peer.
	if _, err := orch.DB().Exec(`UPDATE nodes SET status = 'offline' WHERE id = ?`, nodes[2].id); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(peerIDs(meshBeat(t, orch, nodes[0].id, meshKey('a'))), ","); got != "node-b" {
		t.Fatalf("peers with node-c offline = %s", got)
	}
}

func TestMeshHeartbeatWithoutAUsableKeyLeavesTheNodeOut(t *testing.T) {
	orch, _, nodes := placementRig(t, []string{"203.0.113.10"}, nil)
	if cfg := meshBeat(t, orch, nodes[0].id, ""); cfg != nil {
		t.Fatalf("an agent without a mesh key got %+v", cfg)
	}
	if cfg := meshBeat(t, orch, nodes[0].id, "not-a-wireguard-key"); cfg != nil {
		t.Fatalf("a malformed key got %+v", cfg)
	}
}

// answerActions acknowledges container actions sent to a node and passes their payloads on.
func answerActions(n placedNode, out chan<- string, stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case task := <-n.tasks:
			if a := task.GetContainerAction(); a != nil {
				n.sess.HandleResult(&goployv1.AgentTaskResult{
					TaskId: task.GetTaskId(),
					NodeId: n.id,
					Result: &goployv1.AgentTaskResult_ContainerActionResult{
						ContainerActionResult: &goployv1.ContainerActionResponse{Success: true},
					},
				})
				out <- a.GetAction()
			}
		}
	}
}

func TestMeshDeploySendsTrafficOnlyToNodesThatWentLive(t *testing.T) {
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, nil)
	ctx := context.Background()
	meshBeat(t, orch, nodes[0].id, meshKey('a'))
	meshBeat(t, orch, nodes[1].id, meshKey('b'))

	dep, err := orch.TriggerDeploy(ctx, srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	a, b := receiveDeploy(t, nodes[0]), receiveDeploy(t, nodes[1])
	for _, d := range []*goployv1.DeployRequest{a, b} {
		if d.GetEnvVars()["_GOPLOY_MESH_ROUTING"] != "true" {
			t.Fatalf("a service on two nodes takes mesh traffic: %v", d.GetEnvVars())
		}
		if s := d.GetEnvVars()["_GOPLOY_MESH_SERVERS"]; s != "" {
			t.Fatalf("no node has gone live yet, so none is a backend: %q", s)
		}
	}

	actionsA, actionsB := make(chan string, 10), make(chan string, 10)
	stop := make(chan struct{})
	defer close(stop)
	sendLog(nodes[0], dep.ID, "Live", "live", false)
	sendLog(nodes[1], dep.ID, "Live", "live", false)
	waitDeployStatus(t, orch, dep.ID, "live")
	go answerActions(nodes[0], actionsA, stop)
	go answerActions(nodes[1], actionsB, stop)

	// Once both are live, each node sends part of its traffic to the other over the mesh.
	for _, c := range []struct {
		actions <-chan string
		want    string
	}{{actionsA, "http://10.88.0.2:8088"}, {actionsB, "http://10.88.0.1:8088"}} {
		select {
		case action := <-c.actions:
			var p orchestrator.ServiceRouteSyncPayload
			if err := json.Unmarshal([]byte(strings.TrimPrefix(action, "sync-routes:")), &p); err != nil {
				t.Fatalf("bad payload %q: %v", action, err)
			}
			if !p.MeshRouting || len(p.RemoteServers) != 1 || p.RemoteServers[0] != c.want {
				t.Fatalf("route sync = %+v, want remote %s", p, c.want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no route sync after the deploy went live")
		}
	}

	// A node that goes offline stops being a backend.
	if _, err := orch.DB().Exec(`UPDATE nodes SET status = 'offline' WHERE id = ?`, nodes[1].id); err != nil {
		t.Fatal(err)
	}
	if got := orch.MeshServersFor(ctx, srv, nodes[0].id); len(got) != 0 {
		t.Fatalf("backends with node-b offline = %v", got)
	}
}

func TestMeshSingleNodeServiceHasNoMeshRouting(t *testing.T) {
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10"}, nil)
	meshBeat(t, orch, nodes[0].id, meshKey('a'))
	if _, err := orch.TriggerDeploy(context.Background(), srv.ID); err != nil {
		t.Fatal(err)
	}
	if env := receiveDeploy(t, nodes[0]).GetEnvVars(); env["_GOPLOY_MESH_ROUTING"] != "" || env["_GOPLOY_MESH_SERVERS"] != "" {
		t.Fatalf("a service on one node must deploy as before: %v", env)
	}
}

func TestMeshRemovedPlacementIsNoLongerABackend(t *testing.T) {
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20", "203.0.113.30"}, nil)
	ctx := context.Background()
	for i, k := range []byte{'a', 'b', 'c'} {
		meshBeat(t, orch, nodes[i].id, meshKey(k))
	}
	dep, err := orch.TriggerDeploy(ctx, srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		receiveDeploy(t, n)
		sendLog(n, dep.ID, "Live", "live", false)
	}
	waitDeployStatus(t, orch, dep.ID, "live")
	if got := orch.MeshServersFor(ctx, srv, nodes[0].id); len(got) != 2 {
		t.Fatalf("backends of node-a = %v, want node-b and node-c", got)
	}
	if _, _, err := orch.SetServicePlacements(ctx, srv, []string{nodes[0].id, nodes[1].id}); err != nil {
		t.Fatal(err)
	}
	if got := orch.MeshServersFor(ctx, srv, nodes[0].id); len(got) != 1 || got[0] != "http://10.88.0.2:8088" {
		t.Fatalf("backends after removing node-c = %v", got)
	}
	// Put back, node-c is not a backend until it goes live again.
	if _, _, err := orch.SetServicePlacements(ctx, srv, []string{nodes[0].id, nodes[1].id, nodes[2].id}); err != nil {
		t.Fatal(err)
	}
	if got := orch.MeshServersFor(ctx, srv, nodes[0].id); len(got) != 1 {
		t.Fatalf("a re-added node must go live before it gets traffic: %v", got)
	}
}

func TestMeshNodeJoiningLaterBecomesABackend(t *testing.T) {
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, nil)
	ctx := context.Background()
	meshBeat(t, orch, nodes[0].id, meshKey('a'))

	// node-b deploys before its agent can join the mesh.
	dep, err := orch.TriggerDeploy(ctx, srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	receiveDeploy(t, nodes[0])
	receiveDeploy(t, nodes[1])
	sendLog(nodes[0], dep.ID, "Live", "live", false)
	sendLog(nodes[1], dep.ID, "Live", "live", false)
	waitDeployStatus(t, orch, dep.ID, "live")
	if got := orch.MeshServersFor(ctx, srv, nodes[0].id); len(got) != 0 {
		t.Fatalf("node-b is not in the mesh yet, got backends %v", got)
	}

	actionsA, actionsB := make(chan string, 10), make(chan string, 10)
	stop := make(chan struct{})
	defer close(stop)
	go answerActions(nodes[0], actionsA, stop)
	go answerActions(nodes[1], actionsB, stop)
	for len(actionsA) > 0 { // drop the route sync of the deploy itself
		<-actionsA
	}

	meshBeat(t, orch, nodes[1].id, meshKey('b'))
	deadline := time.After(3 * time.Second)
	for {
		select {
		case action := <-actionsA:
			var p orchestrator.ServiceRouteSyncPayload
			_ = json.Unmarshal([]byte(strings.TrimPrefix(action, "sync-routes:")), &p)
			if len(p.RemoteServers) == 1 && p.RemoteServers[0] == "http://10.88.0.2:8088" {
				return
			}
		case <-deadline:
			t.Fatal("node-a never got node-b as a backend after node-b joined the mesh")
		}
	}
}

func TestResyncRoutesOnConnect(t *testing.T) {
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, nil)
	ctx := context.Background()
	meshBeat(t, orch, nodes[0].id, meshKey('a'))
	meshBeat(t, orch, nodes[1].id, meshKey('b'))
	dep, err := orch.TriggerDeploy(ctx, srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	actions := make(chan string, 50)
	stop := make(chan struct{})
	defer close(stop)
	for _, n := range nodes {
		receiveDeploy(t, n)
		go answerActions(n, actions, stop)
	}
	for _, n := range nodes {
		sendLog(n, dep.ID, "Live", "live", false)
	}
	waitDeployStatus(t, orch, dep.ID, "live")
	drain := func() (syncs int) {
		for {
			select {
			case a := <-actions:
				if strings.HasPrefix(a, "sync-routes:") {
					syncs++
				}
			case <-time.After(300 * time.Millisecond):
				return syncs
			}
		}
	}
	drain() // the deploy's own route sync

	orch.ResyncRoutesOnConnect(ctx, nodes[1].id)
	if n := drain(); n != 2 {
		t.Fatalf("route syncs after node-b connected = %d, want one per node", n)
	}

	set := func(q string, args ...any) {
		t.Helper()
		if _, err := orch.DB().Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	set(`UPDATE deployments SET status = 'deploying' WHERE id = ?`, dep.ID)
	orch.ResyncRoutesOnConnect(ctx, nodes[1].id)
	if n := drain(); n != 0 {
		t.Fatalf("a running deploy writes its own routes, got %d syncs", n)
	}
	set(`UPDATE deployments SET status = 'live' WHERE id = ?`, dep.ID)

	set(`UPDATE services SET status = 'stopped' WHERE id = ?`, srv.ID)
	orch.ResyncRoutesOnConnect(ctx, nodes[1].id)
	orch.ResyncMeshRoutes(ctx, nodes[1].id)
	if n := drain(); n != 0 {
		t.Fatalf("a stopped service must keep no route, got %d syncs", n)
	}
}
