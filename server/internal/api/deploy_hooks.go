package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
)

// deployHookResponse is a deploy hook as the console shows it. Token is only set right after a
// rotation; the server keeps its hash alone.
type deployHookResponse struct {
	orchestrator.DeployHookInfo
	URL   string `json:"url"`
	Token string `json:"token,omitempty"`
}

// deployHookBaseURL is the public origin pipelines call: the console domain when one is set, else
// the origin the operator reached the console on.
func deployHookBaseURL(r *http.Request, orch *orchestrator.Orchestrator) string {
	if d := getAssignedConsoleDomain(r.Context(), orch); d != "" {
		return "https://" + d
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	if i := strings.IndexByte(host, ','); i >= 0 {
		host = strings.TrimSpace(host[:i])
	}
	return scheme + "://" + host
}

func respondDeployHook(w http.ResponseWriter, r *http.Request, orch *orchestrator.Orchestrator, status int, info orchestrator.DeployHookInfo, token string) {
	RespondJSON(w, status, deployHookResponse{
		DeployHookInfo: info,
		URL:            deployHookBaseURL(r, orch) + info.Path,
		Token:          token,
	})
}

// registerDeployHookRoutes lets an operator issue, rotate and revoke a service's deploy hook token.
func registerDeployHookRoutes(r chi.Router, orch *orchestrator.Orchestrator) {
	r.Route("/services/{id}/deploy-hook", func(r chi.Router) {
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			info, err := orch.DeployHook(r.Context(), chi.URLParam(r, "id"))
			if err != nil {
				RespondError(w, http.StatusNotFound, "service not found")
				return
			}
			respondDeployHook(w, r, orch, http.StatusOK, info, "")
		})

		// POST issues a new token and invalidates the previous one.
		r.With(RequireAdmin).Post("/", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			token, info, err := orch.RotateDeployHook(r.Context(), id)
			if err != nil {
				if strings.HasPrefix(err.Error(), "service not found") {
					RespondError(w, http.StatusNotFound, "service not found")
					return
				}
				RespondError(w, http.StatusInternalServerError, "failed to issue deploy hook token")
				return
			}
			auditDeployHook(r, orch, id, "rotate_deploy_hook")
			respondDeployHook(w, r, orch, http.StatusCreated, info, token)
		})

		r.With(RequireAdmin).Delete("/", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			if _, err := orch.Queries().GetServiceByID(r.Context(), id); err != nil {
				RespondError(w, http.StatusNotFound, "service not found")
				return
			}
			if err := orch.DisableDeployHook(r.Context(), id); err != nil {
				RespondError(w, http.StatusInternalServerError, "failed to disable deploy hook")
				return
			}
			auditDeployHook(r, orch, id, "disable_deploy_hook")
			info, _ := orch.DeployHook(r.Context(), id)
			respondDeployHook(w, r, orch, http.StatusOK, info, "")
		})
	})
}

func auditDeployHook(r *http.Request, orch *orchestrator.Orchestrator, serviceID, action string) {
	name := serviceID
	if srv, err := orch.Queries().GetServiceByID(r.Context(), serviceID); err == nil {
		name = srv.Name
	}
	in := orchestrator.AuditLogInput{
		Action:     action,
		TargetType: "service",
		TargetID:   serviceID,
		TargetName: name,
	}
	if user, ok := GetUserFromContext(r.Context()); ok {
		in.ActorID, in.ActorName, in.ActorEmail = user.ID, user.Name, user.Email
	}
	_, _ = orch.RecordAudit(r.Context(), in)
}

// deployHookToken reads the token from "Authorization: Bearer <token>" or "X-Goploy-Token". A query
// string is not accepted: it ends up in access logs.
func deployHookToken(r *http.Request) string {
	if auth := r.Header.Get("Authorization"); len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return strings.TrimSpace(r.Header.Get("X-Goploy-Token"))
}

// registerPublicDeployHookRoutes is the endpoint a CI pipeline calls. It needs no session: the
// service's deploy hook token is the credential.
func registerPublicDeployHookRoutes(r chi.Router, orch *orchestrator.Orchestrator) {
	r.Post("/hooks/deploy/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		// Unknown service and wrong token answer the same, so the endpoint does not reveal ids.
		if !orch.VerifyDeployHook(r.Context(), id, deployHookToken(r)) {
			RespondError(w, http.StatusUnauthorized, "invalid deploy hook token")
			return
		}

		var req orchestrator.DeployHookRequest
		body := http.MaxBytesReader(w, r.Body, 16<<10)
		if err := json.NewDecoder(body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			RespondError(w, http.StatusBadRequest, "body must be JSON: {\"image\", \"commitHash\", \"branch\", \"message\", \"source\"}, every field optional")
			return
		}

		dep, err := orch.TriggerDeployFromHook(r.Context(), id, req)
		if err != nil {
			if errors.Is(err, orchestrator.ErrDeployHookBadRequest) {
				RespondError(w, http.StatusUnprocessableEntity, err.Error())
				return
			}
			RespondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		RespondJSON(w, http.StatusAccepted, map[string]any{
			"deploymentId": dep.ID,
			"status":       dep.Status,
			"serviceId":    id,
		})
	})
}
