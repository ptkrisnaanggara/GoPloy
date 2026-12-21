package deploy_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ptkrisnaanggara/goploy/agent/internal/deploy"
	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

// TestExecuteDeploy_DemoVerifyRepo tests a real git clone and deployment lifecycle against the
// public repository in GOPLOY_DEMO_REPO (a Dockerfile app listening on 8080); it needs network.
func TestExecuteDeploy_DemoVerifyRepo(t *testing.T) {
	repo := os.Getenv("GOPLOY_DEMO_REPO")
	if repo == "" {
		t.Skip("set GOPLOY_DEMO_REPO to a public repository to run the live clone test")
	}
	executor := deploy.NewExecutor(nil) // nil docker client for simulated runtime
	stream := &mockDeployStream{}

	req := &goployv1.DeployRequest{
		DeploymentId: "dep-demo-verify-01",
		ServiceId:    "srv-demo-verify-01",
		ServiceName:  "goploy-demo-verify",
		Repository:   repo,
		Branch:       "main",
		Dockerfile:   "Dockerfile",
		Ports:        []int32{8080},
		Domains: []string{
			"demo.goploy.local",
			"goploy-demo-verify.sslip.io",
		},
		EnvVars: map[string]string{
			"APP_ENV":       "production",
			"PORT":          "8080",
			"CUSTOM_SECRET": "goploysecret123",
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	err := executor.ExecuteDeploy(ctx, req, stream)
	if err != nil {
		t.Fatalf("ExecuteDeploy for goploy-demo-verify failed: %v", err)
	}

	stream.mu.Lock()
	chunks := stream.chunks
	stream.mu.Unlock()

	if len(chunks) < 3 {
		t.Fatalf("expected at least 3 log chunks, got %d", len(chunks))
	}

	// Verify step logs sequence
	stepsSeen := make(map[string]bool)
	var cloneSuccessMsg string
	for _, c := range chunks {
		stepsSeen[c.GetStep()] = true
		if c.GetStep() == "Clone" && strings.Contains(c.GetMessage(), "Successfully cloned") {
			cloneSuccessMsg = c.GetMessage()
		}
	}

	if !stepsSeen["Queued"] {
		t.Errorf("missing Queued step in deployment logs")
	}
	if !stepsSeen["Clone"] {
		t.Errorf("missing Clone step in deployment logs")
	}
	if cloneSuccessMsg == "" {
		t.Errorf("expected successful clone log message for %s", repo)
	}
	if !stepsSeen["Live"] {
		t.Errorf("missing Live step in deployment logs")
	}

	lastChunk := chunks[len(chunks)-1]
	if lastChunk.GetStep() != "Live" {
		t.Errorf("expected final step Live, got %s", lastChunk.GetStep())
	}
}
