package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
)

// hookCall calls the public deploy hook the way a pipeline does: no session, only the hook token.
func hookCall(h http.Handler, serviceID, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/hooks/deploy/"+serviceID, bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-No-Auth", "true") // keep the test router from adding the admin session
	if token != "" {
		req.Header.Set("X-Goploy-Token", token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

type hookBody struct {
	Enabled     bool   `json:"enabled"`
	URL         string `json:"url"`
	Path        string `json:"path"`
	Token       string `json:"token"`
	TokenPrefix string `json:"tokenPrefix"`
	LastUsedAt  string `json:"lastUsedAt"`
}

func decodeHook(t *testing.T, w *httptest.ResponseRecorder) hookBody {
	t.Helper()
	var out hookBody
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	return out
}

func TestDeployHookImageService(t *testing.T) {
	router, orch := setupTestRouter(t)
	ctx := context.Background()

	srv, err := orch.CreateService(ctx, orchestrator.CreateServiceParams{
		ProjectID: "proj-hook",
		Name:      "Partner Dashboard",
		Slug:      "partner-dashboard",
		Type:      "image",
		Image:     "registry.gitlab.com/acme/partner-dashboard:latest",
		Ports:     []int32{8080},
	})
	if err != nil {
		t.Fatal(err)
	}

	// No token yet: the hook is off and refuses every call.
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/services/"+srv.ID+"/deploy-hook", nil))
	if w.Code != http.StatusOK || decodeHook(t, w).Enabled {
		t.Fatalf("a new service has no hook: %d %s", w.Code, w.Body.String())
	}
	if w := hookCall(router, srv.ID, "gpdh_guess", `{}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("hook without a token must be refused: %d", w.Code)
	}

	// Issue a token.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/services/"+srv.ID+"/deploy-hook", nil))
	if w.Code != http.StatusCreated {
		t.Fatalf("rotate: %d %s", w.Code, w.Body.String())
	}
	issued := decodeHook(t, w)
	if !issued.Enabled || !strings.HasPrefix(issued.Token, "gpdh_") || !strings.HasSuffix(issued.URL, "/api/v1/hooks/deploy/"+srv.ID) {
		t.Fatalf("unexpected rotate answer: %+v", issued)
	}
	if !strings.HasPrefix(issued.Token, issued.TokenPrefix) {
		t.Fatalf("prefix %q must start the token", issued.TokenPrefix)
	}

	// The token is never stored in clear.
	var stored string
	_ = orch.DB().QueryRow(`SELECT value FROM cluster_settings WHERE key = ?`, "deploy_hook:"+srv.ID).Scan(&stored)
	if stored == "" || strings.Contains(stored, issued.Token) {
		t.Fatalf("stored hook must hold only a hash, got %q", stored)
	}

	if w := hookCall(router, srv.ID, issued.Token+"x", `{}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("a wrong token must be refused: %d", w.Code)
	}
	if w := hookCall(router, "svc-does-not-exist", issued.Token, `{}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("a token is only valid for its own service: %d", w.Code)
	}

	// Another repository is refused; the image is left alone.
	w = hookCall(router, srv.ID, issued.Token, `{"image":"docker.io/evil/miner:1"}`)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("an image from another repository must be refused: %d %s", w.Code, w.Body.String())
	}

	// A new tag of the same repository deploys.
	w = hookCall(router, srv.ID, issued.Token, `{"image":"registry.gitlab.com/acme/partner-dashboard:1a2b3c4d","message":"Fix login\nlong body","source":"gitlab-ci"}`)
	if w.Code != http.StatusAccepted {
		t.Fatalf("deploy: %d %s", w.Code, w.Body.String())
	}
	var accepted struct {
		DeploymentID string `json:"deploymentId"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &accepted)
	if accepted.DeploymentID == "" {
		t.Fatal("no deployment id")
	}
	after, _ := orch.Queries().GetServiceByID(ctx, srv.ID)
	if after.Image != "registry.gitlab.com/acme/partner-dashboard:1a2b3c4d" {
		t.Fatalf("image not updated: %q", after.Image)
	}
	var trigger, message string
	_ = orch.DB().QueryRow(`SELECT trigger, commit_message FROM deployments WHERE id = ?`, accepted.DeploymentID).Scan(&trigger, &message)
	if trigger != "hook" || message != "Fix login" {
		t.Fatalf("deployment trigger/message = %q/%q", trigger, message)
	}

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/services/"+srv.ID+"/deploy-hook", nil))
	if got := decodeHook(t, w); got.LastUsedAt == "" || got.Token != "" {
		t.Fatalf("GET must show last use and never the token: %+v", got)
	}

	// Rotating invalidates the old token.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/services/"+srv.ID+"/deploy-hook", nil))
	rotated := decodeHook(t, w)
	if w := hookCall(router, srv.ID, issued.Token, `{}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("the previous token must stop working: %d", w.Code)
	}

	// Disabling turns it off.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/services/"+srv.ID+"/deploy-hook", nil))
	if w.Code != http.StatusOK || decodeHook(t, w).Enabled {
		t.Fatalf("disable: %d %s", w.Code, w.Body.String())
	}
	if w := hookCall(router, srv.ID, rotated.Token, `{}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("a disabled hook must refuse its last token: %d", w.Code)
	}
}

func TestDeployHookGitService(t *testing.T) {
	router, orch := setupTestRouter(t)
	ctx := context.Background()

	srv, err := orch.CreateService(ctx, orchestrator.CreateServiceParams{
		ProjectID:  "proj-hook-git",
		Name:       "Web",
		Slug:       "web",
		Type:       "dockerfile",
		Repository: "https://gitlab.com/acme/web.git",
		Branch:     "main",
		Ports:      []int32{8080},
	})
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := orch.RotateDeployHook(ctx, srv.ID)
	if err != nil {
		t.Fatal(err)
	}

	if w := hookCall(router, srv.ID, token, `{"image":"registry.gitlab.com/acme/web:1"}`); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a git service takes a commit, not an image: %d", w.Code)
	}
	if w := hookCall(router, srv.ID, token, `{"commitHash":"not-a-sha"}`); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a malformed commit must be refused: %d", w.Code)
	}

	// Bearer works as well as X-Goploy-Token.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/hooks/deploy/"+srv.ID, strings.NewReader(`{"commitHash":"0123456789abcdef0123456789abcdef01234567","branch":"main"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("deploy with bearer: %d %s", w.Code, w.Body.String())
	}
	after, _ := orch.Queries().GetServiceByID(ctx, srv.ID)
	if after.CommitHash != "0123456789abcdef0123456789abcdef01234567" {
		t.Fatalf("commit not pinned: %q", after.CommitHash)
	}

	// Deleting the service removes its hook.
	dw := httptest.NewRecorder()
	router.ServeHTTP(dw, httptest.NewRequest(http.MethodDelete, "/api/v1/services/"+srv.ID, nil))
	var left int
	_ = orch.DB().QueryRow(`SELECT COUNT(*) FROM cluster_settings WHERE key = ?`, "deploy_hook:"+srv.ID).Scan(&left)
	if left != 0 {
		t.Fatalf("deleting the service must drop its hook (delete answered %d)", dw.Code)
	}
}
