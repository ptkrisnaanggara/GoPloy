package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
)

// applyPlacements fills NodeIDs with every node the service runs on, its primary node first.
func applyPlacements(resp *ServiceResponse, extras map[string][]string) {
	resp.NodeIDs = nil
	if resp.NodeID != "" {
		resp.NodeIDs = append(resp.NodeIDs, resp.NodeID)
	}
	for _, id := range extras[resp.ID] {
		if id != resp.NodeID {
			resp.NodeIDs = append(resp.NodeIDs, id)
		}
	}
}

// ServicePlacementNode is one node a service runs on.
type ServicePlacementNode struct {
	NodeID  string `json:"nodeId"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Primary bool   `json:"primary"`
}

// ServicePlacementsResponse lists the nodes of a service and whether it may run on more than one.
type ServicePlacementsResponse struct {
	Nodes []ServicePlacementNode `json:"nodes"`
	// Unsupported says why the service stays on its primary node; empty when it can be spread.
	Unsupported string `json:"unsupported,omitempty"`
	// Added and Removed are the extra nodes a PUT changed; Added ones serve after the next deploy.
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
}

type updateServicePlacementsRequest struct {
	NodeIDs []string `json:"nodeIds"`
}

func placementsResponse(r *http.Request, orch *orchestrator.Orchestrator, nodeIDs []string, unsupported string) ServicePlacementsResponse {
	out := ServicePlacementsResponse{Nodes: []ServicePlacementNode{}, Unsupported: unsupported}
	for i, id := range nodeIDs {
		n := ServicePlacementNode{NodeID: id, Name: id, Status: "unknown", Primary: i == 0}
		if node, err := orch.Queries().GetNodeByID(r.Context(), id); err == nil {
			if node.Name != "" {
				n.Name = node.Name
			}
			n.Status = node.Status
		}
		out.Nodes = append(out.Nodes, n)
	}
	return out
}

// handleGetServicePlacements lists the nodes a service runs on.
func handleGetServicePlacements(orch *orchestrator.Orchestrator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		srv, err := orch.Queries().GetServiceByID(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			RespondError(w, http.StatusNotFound, "service not found")
			return
		}
		RespondJSON(w, http.StatusOK, placementsResponse(r, orch, orch.ServiceNodeIDs(r.Context(), srv), orchestrator.PlacementUnsupportedReason(srv)))
	}
}

// handleUpdateServicePlacements sets every node a service runs on. The primary node always stays.
// Nodes taken off lose the service's container and routes right away; new nodes get the current
// release with the next deploy.
func handleUpdateServicePlacements(orch *orchestrator.Orchestrator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		srv, err := orch.Queries().GetServiceByID(r.Context(), id)
		if err != nil {
			RespondError(w, http.StatusNotFound, "service not found")
			return
		}
		var req updateServicePlacementsRequest
		if err := DecodeJSON(r, &req); err != nil || req.NodeIDs == nil {
			RespondError(w, http.StatusBadRequest, "send nodeIds, the complete list of nodes")
			return
		}
		added, removed, err := orch.SetServicePlacements(r.Context(), srv, req.NodeIDs)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, orchestrator.ErrPlacementNodeNotFound) {
				status = http.StatusNotFound
			}
			RespondError(w, status, err.Error())
			return
		}
		for _, nodeID := range removed {
			_ = orch.DispatchContainerAction(r.Context(), nodeID, "goploy-app-"+srv.Slug, "remove")
			orch.RequestPlaceholderSync(nodeID)
		}
		orch.RequestPlaceholderSyncForService(r.Context(), srv)
		// The remaining nodes stop forwarding traffic to the removed ones over the mesh.
		if len(removed) > 0 {
			go func(ctx context.Context, serviceID string) {
				_ = orch.SyncServiceRoutes(ctx, serviceID)
			}(context.WithoutCancel(r.Context()), srv.ID)
		}

		_, _ = orch.RecordAudit(r.Context(), orchestrator.AuditLogInput{
			Action:     "update_service_placements",
			TargetType: "service",
			TargetID:   id,
			TargetName: srv.Name,
			IPAddress:  extractRequestIP(r),
			Metadata:   map[string]any{"added": added, "removed": removed},
		})

		resp := placementsResponse(r, orch, orch.ServiceNodeIDs(r.Context(), srv), orchestrator.PlacementUnsupportedReason(srv))
		resp.Added, resp.Removed = added, removed
		RespondJSON(w, http.StatusOK, resp)
	}
}
