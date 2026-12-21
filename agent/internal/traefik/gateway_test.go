package traefik_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/ptkrisnaanggara/goploy/agent/internal/traefik"
)

func writeGateway(t *testing.T, cfg traefik.RouteConfig) (meshDoc, string) {
	t.Helper()
	dir := t.TempDir()
	if err := traefik.WriteDynamicConfig(dir, cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, cfg.ConfigName+".yml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc meshDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid YAML: %v\n%s", err, raw)
	}
	return doc, string(raw)
}

func gatewayConfig() traefik.RouteConfig {
	return traefik.RouteConfig{
		ServiceName:     "web",
		ConfigName:      "web-gateway",
		MeshService:     "web",
		Domains:         []string{"app.example.com"},
		TargetPort:      3000,
		EnableTLS:       true,
		HealthCheckPath: "/healthz",
		MeshRouting:     true,
		GatewayOnly:     true,
		RemoteServers:   []string{"http://10.88.0.2:8088", "http://10.88.0.3:8088"},
	}
}

func TestGatewayRoutesDomainsToRemoteNodesOnly(t *testing.T) {
	doc, raw := writeGateway(t, gatewayConfig())

	secure, ok := doc.HTTP.Routers["web-gateway-secure"]
	if !ok {
		t.Fatalf("no HTTPS router:\n%s", raw)
	}
	if secure.Service != "web-gateway" {
		t.Fatalf("HTTPS router service = %q", secure.Service)
	}
	if len(secure.Middlewares) == 0 || secure.Middlewares[0] != "web-gateway-mesh-tag" {
		t.Fatalf("HTTPS router must tag requests for the mesh, got %v", secure.Middlewares)
	}
	tag := doc.HTTP.Middlewares["web-gateway-mesh-tag"].Headers.CustomRequestHeaders[traefik.MeshServiceHeader]
	if tag != "web" {
		t.Fatalf("mesh tag = %q, want the service name the nodes match on", tag)
	}

	want := []string{"http://10.88.0.2:8088", "http://10.88.0.3:8088"}
	if got := serverURLs(doc, "web-gateway"); !reflect.DeepEqual(got, want) {
		t.Fatalf("servers = %v, want only the remote nodes %v", got, want)
	}
	hc := doc.HTTP.Services["web-gateway"].LoadBalancer.HealthCheck
	if hc == nil || hc.Headers[traefik.MeshServiceHeader] != "web" {
		t.Fatalf("health check must carry the mesh tag, got %+v", hc)
	}

	if _, ok := doc.HTTP.Routers["web-gateway-mesh"]; ok {
		t.Fatal("the gateway must not take mesh traffic for a service it does not run")
	}
	if _, ok := doc.HTTP.Services["web-gateway-local"]; ok {
		t.Fatal("the gateway has no local containers for the service")
	}
	if strings.Contains(raw, "goploy-app-") {
		t.Fatalf("the gateway must not point at a local container:\n%s", raw)
	}
}

func TestGatewayWithoutLiveNodesAnswers503(t *testing.T) {
	cfg := gatewayConfig()
	cfg.RemoteServers = nil
	doc, raw := writeGateway(t, cfg)
	if got := serverURLs(doc, "web-gateway"); len(got) != 0 {
		t.Fatalf("servers = %v, want none", got)
	}
	if !strings.Contains(raw, "servers: []") {
		t.Fatalf("want an empty server list so Traefik answers 503:\n%s", raw)
	}
}

func TestGatewayFileIsRemovedOnItsOwn(t *testing.T) {
	dir := t.TempDir()
	node := traefik.RouteConfig{ServiceName: "web", ConfigName: "web", Domains: []string{"web-1-2-3-4.sslip.io"}, TargetPort: 3000}
	if err := traefik.WriteDynamicConfig(dir, node); err != nil {
		t.Fatal(err)
	}
	if err := traefik.WriteDynamicConfig(dir, gatewayConfig()); err != nil {
		t.Fatal(err)
	}
	if err := traefik.RemoveDynamicConfig(dir, "web-gateway"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "web-gateway.yml")); !os.IsNotExist(err) {
		t.Fatal("gateway file still there")
	}
	if _, err := os.Stat(filepath.Join(dir, "web.yml")); err != nil {
		t.Fatal("removing the gateway file must keep the service's own file")
	}
}
