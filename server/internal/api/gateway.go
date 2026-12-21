package api

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
)

// registerGatewayRoutes serves the gateway: the master taking every service's domains and
// forwarding them over the mesh to the nodes that run each service.
func registerGatewayRoutes(r chi.Router, orch *orchestrator.Orchestrator) {
	r.Route("/gateway", func(r chi.Router) {
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			RespondJSON(w, http.StatusOK, orch.GatewayStatus(r.Context()))
		})
		r.With(RequireAdmin).Put("/", func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Enabled *bool `json:"enabled"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
				RespondError(w, http.StatusBadRequest, `body must be {"enabled": true|false}`)
				return
			}
			st, err := orch.SetGatewayEnabled(r.Context(), *req.Enabled)
			if err != nil {
				RespondError(w, http.StatusInternalServerError, err.Error())
				return
			}
			action := "disable_gateway"
			if *req.Enabled {
				action = "enable_gateway"
			}
			_, _ = orch.RecordAudit(r.Context(), orchestrator.AuditLogInput{
				Action:     action,
				TargetType: "settings",
				TargetID:   "gateway",
				TargetName: "Gateway",
			})
			RespondJSON(w, http.StatusOK, st)
		})
	})
}
