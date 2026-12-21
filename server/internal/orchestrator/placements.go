package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ptkrisnaanggara/goploy/internal/store/db"
)

// ErrPlacementNodeNotFound is returned when a placement names a node the cluster does not have.
var ErrPlacementNodeNotFound = errors.New("node not found")

// PlacementUnsupportedReason says why a service cannot run on more than one node, or "" when it can.
// Anything that keeps state on a node's disk stays on its primary node.
func PlacementUnsupportedReason(srv db.Service) string {
	if srv.Type == "database" {
		return "a database keeps its data on one node's disk"
	}
	if NormalizeServiceType(srv.Type, srv.Image, srv.Repository, srv.ComposeFile) == "compose" {
		return "a Compose stack runs on one node"
	}
	if v := strings.TrimSpace(srv.Volumes); v != "" && v != "[]" {
		return "its volumes live on one node's disk"
	}
	return ""
}

// ExtraPlacementNodeIDs returns the nodes a service runs on besides its primary node, oldest first.
func (o *Orchestrator) ExtraPlacementNodeIDs(ctx context.Context, serviceID string) ([]string, error) {
	rows, err := o.db.QueryContext(ctx,
		`SELECT node_id FROM service_placements WHERE service_id = ? ORDER BY created_at, node_id`, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// AllExtraPlacements maps every service that has extra nodes to those nodes, oldest first.
func (o *Orchestrator) AllExtraPlacements(ctx context.Context) map[string][]string {
	out := map[string][]string{}
	rows, err := o.db.QueryContext(ctx,
		`SELECT service_id, node_id FROM service_placements ORDER BY created_at, node_id`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var sid, nid string
		if rows.Scan(&sid, &nid) == nil {
			out[sid] = append(out[sid], nid)
		}
	}
	return out
}

// ServiceNodeIDs returns every node a service runs on: its primary node first, then the extra
// placements. A service that cannot be spread runs on its primary node only, whatever is stored.
func (o *Orchestrator) ServiceNodeIDs(ctx context.Context, srv db.Service) []string {
	var out []string
	if srv.NodeID != "" {
		out = append(out, srv.NodeID)
	}
	if PlacementUnsupportedReason(srv) != "" {
		return out
	}
	extra, _ := o.ExtraPlacementNodeIDs(ctx, srv.ID)
	for _, id := range extra {
		if id != srv.NodeID {
			out = append(out, id)
		}
	}
	return out
}

// SetServicePlacements makes nodeIDs the complete set of nodes a service runs on. The primary
// node always stays and is dropped from the stored extras. It returns the extra nodes that were
// added and removed, so the caller can deploy to the new ones and clean up the old ones.
func (o *Orchestrator) SetServicePlacements(ctx context.Context, srv db.Service, nodeIDs []string) (added, removed []string, err error) {
	want := make([]string, 0, len(nodeIDs))
	seen := map[string]bool{srv.NodeID: true}
	for _, id := range nodeIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		want = append(want, id)
	}
	if len(want) > 0 {
		if reason := PlacementUnsupportedReason(srv); reason != "" {
			return nil, nil, fmt.Errorf("this service cannot run on more than one node: %s", reason)
		}
	}
	for _, id := range want {
		if _, err := o.queries.GetNodeByID(ctx, id); err != nil {
			return nil, nil, fmt.Errorf("%w: %s", ErrPlacementNodeNotFound, id)
		}
	}

	prev, err := o.ExtraPlacementNodeIDs(ctx, srv.ID)
	if err != nil {
		return nil, nil, err
	}
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM service_placements WHERE service_id = ?`, srv.ID); err != nil {
		return nil, nil, err
	}
	for _, id := range want {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO service_placements (service_id, node_id) VALUES (?, ?)`, srv.ID, id); err != nil {
			return nil, nil, err
		}
	}
	// A node taken off the service no longer counts as running a release of it.
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM service_node_releases WHERE service_id = ? AND node_id != ?
		AND node_id NOT IN (SELECT node_id FROM service_placements WHERE service_id = ?)`,
		srv.ID, srv.NodeID, srv.ID); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}

	prevSet := map[string]bool{}
	for _, id := range prev {
		prevSet[id] = true
		// A stale row naming the primary node is dropped without touching what runs there.
		if !seen[id] && id != srv.NodeID {
			removed = append(removed, id)
		}
	}
	for _, id := range want {
		if !prevSet[id] {
			added = append(added, id)
		}
	}
	return added, removed, nil
}

// DispatchToServiceNodes sends a container action to every node the service runs on. The
// primary node's result is returned; the others are best effort, as an offline node gets the
// current state on its next deploy.
func (o *Orchestrator) DispatchToServiceNodes(ctx context.Context, srv db.Service, containerID, action string) error {
	var primaryErr error
	for i, nodeID := range o.ServiceNodeIDs(ctx, srv) {
		err := o.DispatchContainerAction(ctx, nodeID, containerID, action)
		if i == 0 {
			primaryErr = err
		}
	}
	return primaryErr
}

// RequestPlaceholderSyncForService refreshes the placeholder routes on every node of a service.
func (o *Orchestrator) RequestPlaceholderSyncForService(ctx context.Context, srv db.Service) {
	for _, nodeID := range o.ServiceNodeIDs(ctx, srv) {
		o.RequestPlaceholderSync(nodeID)
	}
}

// nodeCanonicalDomain is the sslip.io name a service answers on at one node's address.
func (o *Orchestrator) nodeCanonicalDomain(ctx context.Context, slug, nodeID string) string {
	nodeIP := "127.0.0.1"
	if node, err := o.queries.GetNodeByID(ctx, nodeID); err == nil {
		if ip := firstNonEmpty(node.PublicIp, node.IpAddress); ip != "" {
			nodeIP = ip
		}
	}
	cleanIP := strings.Split(nodeIP, ":")[0]
	return fmt.Sprintf("%s-%s.sslip.io", slug, strings.ReplaceAll(cleanIP, ".", "-"))
}
