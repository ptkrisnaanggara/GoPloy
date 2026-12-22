package traefik_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/ptkrisnaanggara/goploy/agent/internal/traefik"
)

type meshDoc struct {
	HTTP struct {
		Routers map[string]struct {
			Rule        string   `yaml:"rule"`
			EntryPoints []string `yaml:"entryPoints"`
			Service     string   `yaml:"service"`
			Middlewares []string `yaml:"middlewares"`
		} `yaml:"routers"`
		Middlewares map[string]struct {
			Headers struct {
				CustomRequestHeaders map[string]string `yaml:"customRequestHeaders"`
			} `yaml:"headers"`
			Retry *struct {
				Attempts int      `yaml:"attempts"`
				Status   []string `yaml:"status"`
			} `yaml:"retry"`
		} `yaml:"middlewares"`
		Services map[string]struct {
			LoadBalancer struct {
				Sticky *struct {
					Cookie struct {
						Name     string `yaml:"name"`
						HTTPOnly bool   `yaml:"httpOnly"`
					} `yaml:"cookie"`
				} `yaml:"sticky"`
				HealthCheck *struct {
					Path     string            `yaml:"path"`
					Interval string            `yaml:"interval"`
					Headers  map[string]string `yaml:"headers"`
				} `yaml:"healthCheck"`
				Servers []struct {
					URL string `yaml:"url"`
				} `yaml:"servers"`
			} `yaml:"loadBalancer"`
		} `yaml:"services"`
	} `yaml:"http"`
}

func writeAndParse(t *testing.T, cfg traefik.RouteConfig) (meshDoc, string) {
	t.Helper()
	dir := t.TempDir()
	if err := traefik.WriteDynamicConfig(dir, cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, cfg.ServiceName+".yml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc meshDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid YAML: %v\n%s", err, raw)
	}
	return doc, string(raw)
}

func serverURLs(doc meshDoc, service string) []string {
	var out []string
	for _, s := range doc.HTTP.Services[service].LoadBalancer.Servers {
		out = append(out, s.URL)
	}
	return out
}

func TestWriteDynamicConfig_MeshRoutingSpreadsTrafficAcrossNodes(t *testing.T) {
	doc, raw := writeAndParse(t, traefik.RouteConfig{
		ServiceName:     "web",
		ContainerNames:  []string{"goploy-app-web-r1", "goploy-app-web-r2"},
		Domains:         []string{"app.example.com", "web-1-2-3-4.sslip.io"},
		PathRoutes:      []traefik.PathRoute{{Domain: "api.example.com", Path: "/v1", InternalPath: "/"}},
		TargetPort:      3000,
		EnableTLS:       true,
		HealthCheckPath: "/health",
		MeshRouting:     true,
		RemoteServers:   []string{"http://10.88.0.3:8088", " ", "http://10.88.0.4:8088"},
	})

	want := []string{"http://goploy-app-web-r1:3000", "http://goploy-app-web-r2:3000", "http://10.88.0.3:8088", "http://10.88.0.4:8088"}
	if got := serverURLs(doc, "web"); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("public service servers = %v, want %v", got, want)
	}
	// Forwarded traffic is answered by this node's containers only, so it never loops.
	if got := serverURLs(doc, "web-local"); strings.Join(got, ",") != strings.Join(want[:2], ",") {
		t.Fatalf("local service servers = %v, want %v", got, want[:2])
	}

	// A visitor stays on the node that built the page they are looking at.
	if s := doc.HTTP.Services["web"].LoadBalancer.Sticky; s == nil || s.Cookie.Name != "goploy_web" || !s.Cookie.HTTPOnly {
		t.Fatalf("sticky cookie = %+v, want goploy_web, httpOnly", s)
	}
	if s := doc.HTTP.Services["web-local"].LoadBalancer.Sticky; s != nil {
		t.Fatalf("the node answering forwarded traffic must not set a cookie: %+v", s)
	}

	mesh, ok := doc.HTTP.Routers["web-mesh"]
	if !ok {
		t.Fatalf("no mesh router:\n%s", raw)
	}
	if len(mesh.EntryPoints) != 1 || mesh.EntryPoints[0] != traefik.MeshEntryPoint {
		t.Fatalf("mesh router entry points = %v", mesh.EntryPoints)
	}
	if mesh.Service != "web-local" || mesh.Rule != "Header(`X-Goploy-Mesh-Service`, `web`)" {
		t.Fatalf("mesh router = %+v", mesh)
	}

	// Every public router tags its requests so the other node's mesh router can pick the service.
	for _, name := range []string{"web-secure", "web-preview", "web-path0"} {
		r, ok := doc.HTTP.Routers[name]
		if !ok {
			t.Fatalf("router %s missing:\n%s", name, raw)
		}
		found := false
		for _, m := range r.Middlewares {
			found = found || m == "web-mesh-tag"
		}
		if !found {
			t.Fatalf("router %s does not tag mesh requests: %v", name, r.Middlewares)
		}
		if last := r.Middlewares[len(r.Middlewares)-1]; last != "web-retry" {
			t.Fatalf("router %s must end with the retry, got %v", name, r.Middlewares)
		}
	}
	if v := doc.HTTP.Middlewares["web-mesh-tag"].Headers.CustomRequestHeaders[traefik.MeshServiceHeader]; v != "web" {
		t.Fatalf("mesh tag header = %q", v)
	}

	if r := doc.HTTP.Middlewares["web-retry"].Retry; r == nil || r.Attempts != 3 || strings.Join(r.Status, ",") != "502,503" {
		t.Fatalf("retry = %+v", r)
	}
	if len(mesh.Middlewares) != 0 {
		t.Fatalf("forwarded requests are retried by the node that forwards them: %v", mesh.Middlewares)
	}

	hc := doc.HTTP.Services["web"].LoadBalancer.HealthCheck
	if hc != nil && hc.Interval != "5s" {
		t.Fatalf("health check interval = %s, want 5s across nodes", hc.Interval)
	}
	if hc == nil || hc.Path != "/health" || hc.Headers[traefik.MeshServiceHeader] != "web" {
		t.Fatalf("health check = %+v, want path /health and the mesh header", hc)
	}
}

func TestWriteDynamicConfig_MeshRoutingWithoutRemoteServersStillAnswersTheMesh(t *testing.T) {
	doc, _ := writeAndParse(t, traefik.RouteConfig{
		ServiceName: "web",
		Domains:     []string{"web-5-6-7-8.sslip.io"},
		TargetPort:  80,
		MeshRouting: true,
	})
	if got := serverURLs(doc, "web"); len(got) != 1 || got[0] != "http://goploy-app-web:80" {
		t.Fatalf("servers = %v", got)
	}
	if _, ok := doc.HTTP.Routers["web-mesh"]; !ok {
		t.Fatal("a node with no live peers yet must still accept forwarded traffic")
	}
}

func TestWriteDynamicConfig_MeshRoutingInMaintenanceServesNothing(t *testing.T) {
	doc, _ := writeAndParse(t, traefik.RouteConfig{
		ServiceName:     "web",
		Domains:         []string{"app.example.com"},
		TargetPort:      80,
		MeshRouting:     true,
		RemoteServers:   []string{"http://10.88.0.3:8088"},
		MaintenanceMode: true,
	})
	if got := serverURLs(doc, "web"); len(got) != 0 {
		t.Fatalf("maintenance mode must not forward to other nodes: %v", got)
	}
	if doc.HTTP.Middlewares["web-retry"].Retry != nil {
		t.Fatal("maintenance mode has nothing to retry")
	}
	if got := serverURLs(doc, "web-local"); len(got) != 0 {
		t.Fatalf("maintenance mode must not answer forwarded traffic: %v", got)
	}
}

func TestWriteDynamicConfig_SingleNodeHasNoMeshRouting(t *testing.T) {
	_, raw := writeAndParse(t, traefik.RouteConfig{
		ServiceName: "web",
		Domains:     []string{"app.example.com"},
		TargetPort:  80,
		EnableTLS:   true,
	})
	if strings.Contains(raw, "mesh") || strings.Contains(raw, "web-local") || strings.Contains(raw, "sticky") || strings.Contains(raw, "retry") {
		t.Fatalf("a single-node service must not get mesh routing:\n%s", raw)
	}
}
