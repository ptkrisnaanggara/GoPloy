package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/ptkrisnaanggara/goploy/internal/store/db"
)

// The gateway is the master node taking every service's domains. DNS for all domains points at
// the master's address; Traefik on the master terminates TLS and forwards each request over the
// mesh to the nodes that run the service, which match it by MeshServiceHeader. The other nodes
// keep only their own sslip.io names and need no public ports 80 and 443.
//
// While the master is not in the mesh, services keep routing their domains on their own nodes.

const gatewaySettingKey = "gateway_settings"

// gatewaySettings is what the operator chose; GatewayStatus adds what the cluster can do.
type gatewaySettings struct {
	Enabled bool `json:"enabled"`
}

// GatewayStatus describes the gateway for the console and the API.
type GatewayStatus struct {
	Enabled bool `json:"enabled"`
	// Active is true when the gateway is enabled and the master is online and in the mesh, so
	// services are routed through it.
	Active   bool   `json:"active"`
	NodeID   string `json:"nodeId"`
	NodeName string `json:"nodeName"`
	// Address is the master's public address: the one every domain should point at.
	Address string `json:"address"`
	// Reason says why an enabled gateway is not active.
	Reason string `json:"reason,omitempty"`
}

func (o *Orchestrator) loadGatewaySettings(ctx context.Context) gatewaySettings {
	var s gatewaySettings
	if row, err := o.queries.GetSetting(ctx, gatewaySettingKey); err == nil {
		_ = json.Unmarshal([]byte(row.Value), &s)
	}
	return s
}

// GatewayStatus reports whether the gateway is enabled and whether it can route traffic now.
func (o *Orchestrator) GatewayStatus(ctx context.Context) GatewayStatus {
	st := GatewayStatus{Enabled: o.loadGatewaySettings(ctx).Enabled, NodeID: o.MasterNodeID()}
	node, err := o.queries.GetNodeByID(ctx, st.NodeID)
	if err != nil {
		st.Reason = "the master node is not registered yet"
		return st
	}
	st.NodeName = node.Name
	st.Address = meshEndpointHost(firstNonEmpty(node.PublicIp, node.IpAddress))
	if !st.Enabled {
		return st
	}
	if node.Status == "offline" {
		st.Reason = "the master node is offline"
		return st
	}
	var meshIP string
	if o.db.QueryRowContext(ctx, `SELECT mesh_ip FROM node_mesh WHERE node_id = ?`, st.NodeID).Scan(&meshIP) != nil || meshIP == "" {
		st.Reason = "the master node has not joined the mesh; check its agent log"
		return st
	}
	st.Active = true
	return st
}

// SetGatewayEnabled turns the gateway on or off and moves every service's routes accordingly.
func (o *Orchestrator) SetGatewayEnabled(ctx context.Context, enabled bool) (GatewayStatus, error) {
	b, _ := json.Marshal(gatewaySettings{Enabled: enabled})
	if _, err := o.queries.SetSetting(ctx, db.SetSettingParams{Key: gatewaySettingKey, Value: string(b)}); err != nil {
		return GatewayStatus{}, err
	}
	go o.ResyncAllRoutes(context.WithoutCancel(ctx))
	return o.GatewayStatus(ctx), nil
}

// gatewayRoutable reports whether a service's domains can go through the gateway. Databases
// take no HTTP traffic, and a Compose stack routes its domains to several containers by itself.
func gatewayRoutable(srv db.Service) bool {
	if srv.Type == "database" {
		return false
	}
	return NormalizeServiceType(srv.Type, srv.Image, srv.Repository, srv.ComposeFile) != "compose" &&
		strings.TrimSpace(srv.ComposeFile) == ""
}

// gatewayFor returns the gateway node when the service's domains go through it.
func (o *Orchestrator) gatewayFor(ctx context.Context, srv db.Service) (string, bool) {
	if !gatewayRoutable(srv) {
		return "", false
	}
	st := o.GatewayStatus(ctx)
	if !st.Active {
		return "", false
	}
	return st.NodeID, true
}

// gatewayConfigName names the routing file the gateway writes for a service it does not run.
// It starts with the service's slug, so removing the service on the gateway removes it too.
func gatewayConfigName(slug string) string {
	return slug + "-gateway"
}

// nodeOnlyDomains keeps the domains a node answers on itself while the gateway takes the
// operator's domains: its sslip.io and nip.io names.
func nodeOnlyDomains(domains []string) []string {
	var out []string
	for _, d := range domains {
		d = strings.TrimSpace(d)
		if strings.HasSuffix(d, ".sslip.io") || strings.HasSuffix(d, ".nip.io") {
			out = append(out, d)
		}
	}
	return out
}

// syncGatewayRoute writes or removes the gateway's routing file for a service. base is the
// service's route payload with the operator's domains; nodes are the nodes it runs on.
func (o *Orchestrator) syncGatewayRoute(ctx context.Context, srv db.Service, base ServiceRouteSyncPayload, nodes []string) {
	gw, via := o.gatewayFor(ctx, srv)
	if !via {
		return
	}
	for _, n := range nodes {
		if n == gw {
			// The gateway runs the service and routes its domains in the service's own file.
			o.removeGatewayRoute(ctx, srv.Slug, gw)
			return
		}
	}
	p := ServiceRouteSyncPayload{
		ServiceName:     srv.Slug,
		ConfigName:      gatewayConfigName(srv.Slug),
		MeshService:     srv.Slug,
		Domains:         base.Domains,
		PathRoutes:      base.PathRoutes,
		TargetPort:      base.TargetPort,
		EnableTLS:       base.EnableTLS,
		MaintenanceMode: base.MaintenanceMode,
		HealthCheckPath: base.HealthCheckPath,
		MeshRouting:     true,
		GatewayOnly:     true,
		RemoteServers:   o.meshServersOf(ctx, srv, nodes, gw),
	}
	b, err := json.Marshal(p)
	if err != nil {
		return
	}
	if err := o.DispatchContainerAction(ctx, gw, "goploy-app-"+srv.Slug, "sync-routes:"+string(b)); err != nil {
		log.Printf("[gateway] route service %s on %s: %v", srv.Slug, gw, err)
	}
}

// removeGatewayRoute removes the gateway's routing file for a service, if it has one.
func (o *Orchestrator) removeGatewayRoute(ctx context.Context, slug, gw string) {
	p := ServiceRouteSyncPayload{ServiceName: slug, ConfigName: gatewayConfigName(slug)}
	b, _ := json.Marshal(p)
	_ = o.DispatchContainerAction(ctx, gw, "goploy-app-"+slug, "sync-routes:"+string(b))
}

// RemoveGatewayRoute drops a deleted service's domains from the gateway.
func (o *Orchestrator) RemoveGatewayRoute(ctx context.Context, srv db.Service) {
	if gw, via := o.gatewayFor(ctx, srv); via {
		o.removeGatewayRoute(ctx, srv.Slug, gw)
	}
}

// ResyncAllRoutes refreshes the routes of every service. It runs when the gateway is turned on
// or off and when the master joins the mesh. Turning the gateway off also removes its files.
func (o *Orchestrator) ResyncAllRoutes(ctx context.Context) {
	services, err := o.queries.ListAllServices(ctx)
	if err != nil {
		log.Printf("[gateway] list services: %v", err)
		return
	}
	active := o.GatewayStatus(ctx).Active
	for _, srv := range services {
		if !gatewayRoutable(srv) {
			continue
		}
		if !active {
			o.removeGatewayRoute(ctx, srv.Slug, o.MasterNodeID())
		}
		if err := o.SyncServiceRoutes(ctx, srv.ID); err != nil {
			log.Printf("[gateway] sync routes of service %s: %v", srv.Slug, err)
		}
	}
}

// meshServersOf returns the mesh addresses of the service's nodes other than exclude that are
// online, in the mesh and live with the service.
func (o *Orchestrator) meshServersOf(ctx context.Context, srv db.Service, nodes []string, exclude string) []string {
	var out []string
	for _, other := range nodes {
		if other == exclude {
			continue
		}
		var meshIP, status string
		err := o.db.QueryRowContext(ctx,
			`SELECT m.mesh_ip, n.status FROM node_mesh m JOIN nodes n ON n.id = m.node_id WHERE m.node_id = ?`,
			other).Scan(&meshIP, &status)
		if err != nil || status == "offline" {
			continue
		}
		if !o.nodeHasRelease(ctx, srv, other) {
			continue
		}
		out = append(out, fmt.Sprintf("http://%s:%d", meshIP, MeshHTTPPort))
	}
	return out
}
