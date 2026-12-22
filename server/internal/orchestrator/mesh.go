package orchestrator

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net"
	"slices"
	"strings"

	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"

	"github.com/ptkrisnaanggara/goploy/internal/store/db"
)

// The mesh is a WireGuard network between the nodes. Every node gets one address in MeshCIDR,
// and Traefik on each node listens on MeshHTTPPort for traffic that other nodes forward to it.
const (
	MeshCIDR     = "10.88.0.0/16"
	MeshHTTPPort = 8088
)

// meshPrefixLen is the prefix length of MeshCIDR.
const meshPrefixLen = 16

// validMeshKey reports whether k looks like a WireGuard public key: 32 bytes in base64.
func validMeshKey(k string) bool {
	b, err := base64.StdEncoding.DecodeString(k)
	return err == nil && len(b) == 32
}

// meshIPAt returns the n-th host address of MeshCIDR, counting from 1.
func meshIPAt(n int) string {
	return fmt.Sprintf("10.88.%d.%d", n/256, n%256)
}

// updateNodeMesh records the mesh key a node reported, gives the node a mesh address on its first
// report, and returns the configuration the node should apply. It returns nil when the node did
// not report a key, so an agent without WireGuard keeps working as before.
func (o *Orchestrator) updateNodeMesh(ctx context.Context, nodeID, publicKey string, listenPort int32) (*goployv1.MeshConfig, error) {
	publicKey = strings.TrimSpace(publicKey)
	if publicKey == "" || !validMeshKey(publicKey) {
		return nil, nil
	}
	if listenPort <= 0 || listenPort > 65535 {
		listenPort = 51820
	}

	var meshIP string
	err := o.db.QueryRowContext(ctx, `SELECT mesh_ip FROM node_mesh WHERE node_id = ?`, nodeID).Scan(&meshIP)
	switch {
	case err == nil:
		if _, err := o.db.ExecContext(ctx,
			`UPDATE node_mesh SET public_key = ?, listen_port = ?, updated_at = CURRENT_TIMESTAMP
			 WHERE node_id = ? AND (public_key != ? OR listen_port != ?)`,
			publicKey, listenPort, nodeID, publicKey, listenPort); err != nil {
			return nil, err
		}
	case errors.Is(err, sql.ErrNoRows):
		meshIP, err = o.allocateMeshIP(ctx, nodeID, publicKey, listenPort)
		if err != nil {
			return nil, err
		}
		log.Printf("[mesh] node %s joined the mesh as %s", nodeID, meshIP)
		// The node's existing releases become backends of the services' other nodes.
		go o.ResyncMeshRoutes(context.WithoutCancel(ctx), nodeID)
	default:
		return nil, err
	}

	peers, err := o.meshPeers(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	return &goployv1.MeshConfig{
		Address: fmt.Sprintf("%s/%d", meshIP, meshPrefixLen),
		Peers:   peers,
	}, nil
}

// allocateMeshIP stores the node's key under the lowest free address of MeshCIDR. Two nodes that
// join at once can pick the same address; the UNIQUE index refuses the second, which tries again.
func (o *Orchestrator) allocateMeshIP(ctx context.Context, nodeID, publicKey string, listenPort int32) (string, error) {
	for attempt := 0; attempt < 5; attempt++ {
		used := map[string]bool{}
		rows, err := o.db.QueryContext(ctx, `SELECT mesh_ip FROM node_mesh`)
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var ip string
			if rows.Scan(&ip) == nil {
				used[ip] = true
			}
		}
		rows.Close()

		ip := ""
		// .0.0 is the network address and .255.255 the broadcast address.
		for n := 1; n < 256*256-1; n++ {
			if c := meshIPAt(n); !used[c] {
				ip = c
				break
			}
		}
		if ip == "" {
			return "", fmt.Errorf("the mesh address range %s is full", MeshCIDR)
		}
		_, err = o.db.ExecContext(ctx,
			`INSERT INTO node_mesh (node_id, public_key, listen_port, mesh_ip) VALUES (?, ?, ?, ?)`,
			nodeID, publicKey, listenPort, ip)
		if err == nil {
			return ip, nil
		}
		if !strings.Contains(strings.ToLower(err.Error()), "unique") {
			return "", err
		}
	}
	return "", fmt.Errorf("could not allocate a mesh address for node %s", nodeID)
}

// meshPeers lists every other node in the mesh that is online and has an address to reach it on.
func (o *Orchestrator) meshPeers(ctx context.Context, nodeID string) ([]*goployv1.MeshPeer, error) {
	rows, err := o.db.QueryContext(ctx, `
		SELECT m.node_id, m.public_key, m.listen_port, m.mesh_ip, n.public_ip, n.ip_address
		FROM node_mesh m JOIN nodes n ON n.id = m.node_id
		WHERE m.node_id != ? AND n.status != 'offline'
		ORDER BY m.mesh_ip`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var peers []*goployv1.MeshPeer
	for rows.Next() {
		var id, key, meshIP, publicIP, ipAddr string
		var port int
		if err := rows.Scan(&id, &key, &port, &meshIP, &publicIP, &ipAddr); err != nil {
			return nil, err
		}
		host := meshEndpointHost(firstNonEmpty(publicIP, ipAddr))
		if host == "" {
			continue
		}
		peers = append(peers, &goployv1.MeshPeer{
			NodeId:    id,
			PublicKey: key,
			Endpoint:  net.JoinHostPort(host, fmt.Sprint(port)),
			MeshIp:    meshIP,
		})
	}
	return peers, rows.Err()
}

// meshEndpointHost strips a port from a node address and refuses loopback addresses, which no
// other node can reach.
func meshEndpointHost(addr string) string {
	addr = strings.TrimSpace(addr)
	if h, _, err := net.SplitHostPort(addr); err == nil {
		addr = h
	}
	if addr == "" || addr == "localhost" {
		return ""
	}
	if ip := net.ParseIP(addr); ip != nil && ip.IsLoopback() {
		return ""
	}
	return addr
}

// recordNodeRelease notes that a service went live on a node, so other nodes start sending it
// traffic.
func (o *Orchestrator) recordNodeRelease(ctx context.Context, serviceID, nodeID, deploymentID string) {
	_, _ = o.db.ExecContext(ctx, `
		INSERT INTO service_node_releases (service_id, node_id, deployment_id) VALUES (?, ?, ?)
		ON CONFLICT(service_id, node_id) DO UPDATE SET deployment_id = excluded.deployment_id, updated_at = CURRENT_TIMESTAMP`,
		serviceID, nodeID, deploymentID)
}

// nodeHasRelease reports whether the service has gone live on the node. The primary node of a
// service deployed before releases were recorded counts as live once the service has a live or
// superseded deployment.
func (o *Orchestrator) nodeHasRelease(ctx context.Context, srv db.Service, nodeID string) bool {
	var one int
	if o.db.QueryRowContext(ctx,
		`SELECT 1 FROM service_node_releases WHERE service_id = ? AND node_id = ?`, srv.ID, nodeID).Scan(&one) == nil {
		return true
	}
	if nodeID != srv.NodeID {
		return false
	}
	return o.db.QueryRowContext(ctx,
		`SELECT 1 FROM deployments WHERE service_id = ? AND status IN ('live', 'superseded') LIMIT 1`, srv.ID).Scan(&one) == nil
}

// MeshServersFor returns the backend URLs through which node nodeID reaches the service's
// containers on its other nodes: each other node that is online, in the mesh, and has gone live
// with the service. The list is empty for a service on one node.
func (o *Orchestrator) MeshServersFor(ctx context.Context, srv db.Service, nodeID string) []string {
	nodes := o.ServiceNodeIDs(ctx, srv)
	if len(nodes) < 2 {
		return nil
	}
	return o.meshServersOf(ctx, srv, nodes, nodeID)
}

// ResyncMeshRoutes refreshes the routes of every service that runs on more than one node, or goes
// through the gateway, and has a release on nodeID, so the other nodes add or drop it as a backend. It is called when a node
// joins the mesh, goes offline or comes back.
func (o *Orchestrator) ResyncMeshRoutes(ctx context.Context, nodeID string) {
	gw := o.GatewayStatus(ctx)
	if gw.Enabled && nodeID == gw.NodeID {
		// The gateway joined, left or came back: every service routes through it or stops to.
		o.ResyncAllRoutes(ctx)
		return
	}
	// Through the gateway, a service on one node also needs its routes refreshed, so the
	// gateway adds or drops that node.
	rows, err := o.db.QueryContext(ctx, `
		SELECT DISTINCT s.id FROM services s LEFT JOIN service_placements p ON p.service_id = s.id
		WHERE (p.service_id IS NOT NULL OR ?) AND (s.node_id = ? OR p.node_id = ?)`, gw.Active, nodeID, nodeID)
	if err != nil {
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		srv, err := o.queries.GetServiceByID(ctx, id)
		// A stopped service keeps no route, so its domains show the placeholder.
		if err != nil || srv.Status == "stopped" || !o.nodeHasRelease(ctx, srv, nodeID) {
			continue
		}
		if err := o.SyncServiceRoutes(ctx, id); err != nil {
			log.Printf("[mesh] resync routes of service %s after node %s changed: %v", id, nodeID, err)
		}
	}
}

// ResyncRoutesOnConnect sends the routes of the services a node shares with other nodes again when
// its agent connects. An agent that was updated then writes them the way its new version does, and
// a node that missed a change while it was away catches up.
func (o *Orchestrator) ResyncRoutesOnConnect(ctx context.Context, nodeID string) {
	services, err := o.queries.ListAllServices(ctx)
	if err != nil {
		log.Printf("[mesh] list services: %v", err)
		return
	}
	for _, srv := range services {
		if srv.Status == "stopped" || !gatewayRoutable(srv) {
			continue
		}
		nodes := o.ServiceNodeIDs(ctx, srv)
		gw, viaGateway := o.gatewayFor(ctx, srv)
		if len(nodes) < 2 && !viaGateway {
			continue
		}
		if !(slices.Contains(nodes, nodeID) && o.nodeHasRelease(ctx, srv, nodeID)) &&
			!(viaGateway && nodeID == gw && o.HasLiveDeployment(ctx, srv.ID)) {
			continue
		}
		// A running deploy writes the routes itself once its containers are healthy.
		var one int
		if o.db.QueryRowContext(ctx,
			`SELECT 1 FROM deployments WHERE service_id = ? AND status IN ('building', 'deploying') LIMIT 1`, srv.ID).Scan(&one) == nil {
			continue
		}
		if err := o.SyncServiceRoutes(ctx, srv.ID); err != nil {
			log.Printf("[mesh] resync routes of service %s after node %s connected: %v", srv.ID, nodeID, err)
		}
	}
}

// setMeshServersEnv passes the service's backends on other nodes to the agent's deploy, which
// writes them into the route it promotes once the new release is healthy.
func setMeshServersEnv(env map[string]string, servers []string) {
	if len(servers) == 0 {
		delete(env, "_GOPLOY_MESH_SERVERS")
		return
	}
	env["_GOPLOY_MESH_SERVERS"] = strings.Join(servers, ",")
}
