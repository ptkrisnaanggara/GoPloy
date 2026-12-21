package config

import (
	"path/filepath"
	"testing"
)

func TestLoadPrefersCanonicalDeploymentVariables(t *testing.T) {
	t.Setenv("GOPLOY_HTTP_PORT", "9090")
	t.Setenv("GOPLOY_PORT", "8080")
	t.Setenv("GOPLOY_INITIAL_ADMIN_EMAIL", "ops@example.com")
	t.Setenv("GOPLOY_ADMIN_EMAIL", "legacy@example.com")
	t.Setenv("GOPLOY_INITIAL_ADMIN_PASSWORD", "canonical-password")
	t.Setenv("GOPLOY_ADMIN_PASSWORD", "legacy-password")

	cfg := Load()

	if cfg.Port != "9090" {
		t.Fatalf("expected GOPLOY_HTTP_PORT, got %q", cfg.Port)
	}
	if cfg.AdminEmail != "ops@example.com" {
		t.Fatalf("expected canonical admin email, got %q", cfg.AdminEmail)
	}
	if cfg.AdminPassword != "canonical-password" {
		t.Fatalf("expected canonical admin password, got %q", cfg.AdminPassword)
	}
}

func TestLoadFallsBackToLegacyVariables(t *testing.T) {
	t.Setenv("GOPLOY_HTTP_PORT", "")
	t.Setenv("GOPLOY_PORT", "8081")
	t.Setenv("GOPLOY_INITIAL_ADMIN_EMAIL", "")
	t.Setenv("GOPLOY_ADMIN_EMAIL", "legacy@example.com")
	t.Setenv("GOPLOY_INITIAL_ADMIN_PASSWORD", "")
	t.Setenv("GOPLOY_ADMIN_PASSWORD", "legacy-password")

	cfg := Load()

	if cfg.Port != "8081" {
		t.Fatalf("expected legacy GOPLOY_PORT, got %q", cfg.Port)
	}
	if cfg.AdminEmail != "legacy@example.com" {
		t.Fatalf("expected legacy admin email, got %q", cfg.AdminEmail)
	}
	if cfg.AdminPassword != "legacy-password" {
		t.Fatalf("expected legacy admin password, got %q", cfg.AdminPassword)
	}
}

func TestDefaultBootstrapDirUsesSharedTraefikDir(t *testing.T) {
	shared := t.TempDir()
	if got := defaultBootstrapDir(shared); got != filepath.Join(shared, ".goploy-bootstrap") {
		t.Fatalf("expected hidden folder inside the shared dir, got %q", got)
	}
	if got := defaultBootstrapDir(filepath.Join(shared, "missing")); got != "" {
		t.Fatalf("bootstrap must be disabled when the shared dir is absent, got %q", got)
	}
}
