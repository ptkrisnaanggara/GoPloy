package orchestrator_test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
	"github.com/ptkrisnaanggara/goploy/internal/store/db"
	"github.com/ptkrisnaanggara/goploy/internal/testutil"
	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

// gatewayRig is placementRig plus a connected master node at 198.51.100.1. The workers join the
// mesh first, so they get 10.88.0.1 and 10.88.0.2; the master joins only when joinMaster is set.
func gatewayRig(t *testing.T, joinMaster bool) (*orchestrator.Orchestrator, db.Service, []placedNode, placedNode) {
	t.Helper()
	orch, srv, nodes := placementRig(t, []string{"203.0.113.10", "203.0.113.20"}, nil)
	ctx := context.Background()
	master := placedNode{id: orch.MasterNodeID(), tasks: make(chan *goployv1.MasterTask, 10)}
	if _, err := testutil.RegisterNode(orch, ctx, &goployv1.RegisterNodeRequest{
		NodeId: master.id, Name: "Master", IpAddress: "198.51.100.1", PublicIp: "198.51.100.1", Role: "master",
	}); err != nil {
		t.Fatalf("RegisterNode master: %v", err)
	}
	master.sess = orch.RegisterAgentSession(master.id, master.tasks)
	t.Cleanup(func() { orch.UnregisterAgentSession(master.id) })
	meshBeat(t, orch, nodes[0].id, meshKey('a'))
	meshBeat(t, orch, nodes[1].id, meshKey('b'))
	if _, err := orch.Queries().SetSetting(ctx, db.SetSettingParams{Key: "gateway_settings", Value: `{"enabled":true}`}); err != nil {
		t.Fatal(err)
	}
	if joinMaster {
		// The gateway joining the mesh moves every service's routes; answer that resync.
		meshBeat(t, orch, master.id, meshKey('m'))
		drainActions(append([]placedNode{master}, nodes...), 300*time.Millisecond)
	}
	return orch, srv, nodes, master
}

// drainActions answers the container actions sent to the nodes for a while and drops them.
func drainActions(nodes []placedNode, d time.Duration) {
	sink := make(chan string, 100)
	stop := make(chan struct{})
	for _, n := range nodes {
		go answerActions(n, sink, stop)
	}
	time.Sleep(d)
	close(stop)
}

// routeSync waits for the next route sync sent to a node.
func routeSync(t *testing.T, actions <-chan string, who string) orchestrator.ServiceRouteSyncPayload {
	t.Helper()
	select {
	case action := <-actions:
		var p orchestrator.ServiceRouteSyncPayload
		if err := json.Unmarshal([]byte(strings.TrimPrefix(action, "sync-routes:")), &p); err != nil {
			t.Fatalf("%s: bad payload %q: %v", who, action, err)
		}
		return p
	case <-time.After(3 * time.Second):
		t.Fatalf("%s: no route sync", who)
	}
	return orchestrator.ServiceRouteSyncPayload{}
}

func TestGatewayTakesTheDomainsAndForwardsToLiveNodes(t *testing.T) {
	orch, srv, nodes, master := gatewayRig(t, true)
	ctx := context.Background()

	st := orch.GatewayStatus(ctx)
	if !st.Active || st.Address != "198.51.100.1" || st.NodeID != master.id {
		t.Fatalf("status = %+v", st)
	}

	dep, err := orch.TriggerDeploy(ctx, srv.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		d := receiveDeploy(t, n)
		for _, domain := range d.GetDomains() {
			if !strings.HasSuffix(domain, ".sslip.io") {
				t.Fatalf("%s got the operator's domain %q; the gateway has it", n.id, domain)
			}
		}
		if d.GetEnvVars()["_GOPLOY_MESH_ROUTING"] != "true" {
			t.Fatalf("%s must take the gateway's traffic over the mesh", n.id)
		}
	}

	actionsA, actionsB, actionsM := make(chan string, 10), make(chan string, 10), make(chan string, 10)
	stop := make(chan struct{})
	defer close(stop)
	go answerActions(nodes[0], actionsA, stop)
	go answerActions(nodes[1], actionsB, stop)
	go answerActions(master, actionsM, stop)
	sendLog(nodes[0], dep.ID, "Live", "live", false)
	sendLog(nodes[1], dep.ID, "Live", "live", false)
	waitDeployStatus(t, orch, dep.ID, "live")

	for _, c := range []struct {
		actions <-chan string
		id      string
	}{{actionsA, nodes[0].id}, {actionsB, nodes[1].id}} {
		p := routeSync(t, c.actions, c.id)
		if len(p.Domains) != 1 || !strings.HasSuffix(p.Domains[0], ".sslip.io") || !p.MeshRouting {
			t.Fatalf("%s route sync = %+v, want only its sslip.io name and mesh routing", c.id, p)
		}
	}

	gw := routeSync(t, actionsM, "master")
	if gw.ConfigName != "web-gateway" || gw.MeshService != "web" || !gw.GatewayOnly || !gw.MeshRouting {
		t.Fatalf("gateway payload = %+v", gw)
	}
	if !reflect.DeepEqual(gw.Domains, []string{"web.example.com"}) {
		t.Fatalf("gateway domains = %v", gw.Domains)
	}
	want := []string{"http://10.88.0.1:8088", "http://10.88.0.2:8088"}
	if !reflect.DeepEqual(gw.RemoteServers, want) {
		t.Fatalf("gateway backends = %v, want %v", gw.RemoteServers, want)
	}
}

func TestGatewayWaitsForTheMasterToJoinTheMesh(t *testing.T) {
	orch, srv, nodes, _ := gatewayRig(t, false)
	ctx := context.Background()

	st := orch.GatewayStatus(ctx)
	if !st.Enabled || st.Active || st.Reason == "" {
		t.Fatalf("status = %+v, want enabled but not active, with a reason", st)
	}
	if _, err := orch.TriggerDeploy(ctx, srv.ID); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, domain := range receiveDeploy(t, nodes[0]).GetDomains() {
		found = found || domain == "web.example.com"
	}
	if !found {
		t.Fatal("until the gateway is active, nodes keep routing the operator's domains")
	}
}

func TestGatewayLeavesDatabasesAlone(t *testing.T) {
	orch, _, nodes, _ := gatewayRig(t, true)
	ctx := context.Background()
	dbSrv, err := orch.CreateService(ctx, orchestrator.CreateServiceParams{
		ProjectID: "proj-spread", NodeID: nodes[0].id, Name: "Postgres", Slug: "pg",
		Type: "database", Image: "postgres:17", Ports: []int32{5432},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := orch.TriggerDeploy(ctx, dbSrv.ID); err != nil {
		t.Fatal(err)
	}
	if env := receiveDeploy(t, nodes[0]).GetEnvVars(); env["_GOPLOY_MESH_ROUTING"] != "" {
		t.Fatalf("a database takes no HTTP traffic through the gateway: %v", env)
	}
}

func TestGatewayStatusWhenDisabled(t *testing.T) {
	orch, _, _, _ := gatewayRig(t, true)
	ctx := context.Background()
	if _, err := orch.Queries().SetSetting(ctx, db.SetSettingParams{Key: "gateway_settings", Value: `{"enabled":false}`}); err != nil {
		t.Fatal(err)
	}
	if st := orch.GatewayStatus(ctx); st.Enabled || st.Active || st.Address != "198.51.100.1" {
		t.Fatalf("status = %+v", st)
	}
}
