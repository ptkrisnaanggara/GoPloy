package mesh

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

const (
	keyA = "YWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWE="
	keyB = "YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI="
)

type fakeRunner struct {
	mu      sync.Mutex
	scripts []string
	out     string
	code    int
}

func (f *fakeRunner) RunHostHelperWait(_ context.Context, prefix, cmd string) (string, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scripts = append(f.scripts, prefix+"\n"+cmd)
	if prefix == "goploy-mesh-setup" {
		return f.out, f.code, nil
	}
	return "", 0, nil
}

func (f *fakeRunner) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.scripts...)
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestStatusReportsTheKeyOnceTheInterfaceIsUp(t *testing.T) {
	run := &fakeRunner{out: "some noise\nGOPLOY_MESH_PUBKEY " + keyA + "\n"}
	m := New(run, 0)
	if key, _ := m.Status(); key != "" {
		t.Fatalf("key before setup finished = %q", key)
	}
	waitFor(t, func() bool { k, _ := m.Status(); return k != "" })
	key, port := m.Status()
	if key != keyA || port != DefaultPort {
		t.Fatalf("Status() = %q, %d", key, port)
	}
	if n := len(run.calls()); n != 1 {
		t.Fatalf("setup ran %d times, want once", n)
	}
}

func TestStatusWaitsBeforeRetryingAFailedSetup(t *testing.T) {
	run := &fakeRunner{out: "Traefik has no mesh entry point", code: 3}
	m := New(run, 51999)
	m.Status()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return !m.busy && len(run.calls()) == 1
	})
	for i := 0; i < 5; i++ {
		if key, _ := m.Status(); key != "" {
			t.Fatalf("a node that failed setup must not report a key, got %q", key)
		}
	}
	time.Sleep(20 * time.Millisecond)
	if n := len(run.calls()); n != 1 {
		t.Fatalf("setup ran %d times right after failing, want 1", n)
	}
}

func TestApplyOnlyAfterSetupAndOnlyWhenChanged(t *testing.T) {
	run := &fakeRunner{out: "GOPLOY_MESH_PUBKEY " + keyA}
	m := New(run, 0)
	cfg := &goployv1.MeshConfig{
		Address: "10.88.0.2/16",
		Peers:   []*goployv1.MeshPeer{{NodeId: "node-b", PublicKey: keyB, Endpoint: "203.0.113.7:51820", MeshIp: "10.88.0.3"}},
	}
	m.Apply(cfg) // not joined yet: ignored
	if n := len(run.calls()); n != 0 {
		t.Fatalf("Apply before setup ran %d helpers", n)
	}
	m.Status()
	waitFor(t, func() bool { k, _ := m.Status(); return k != "" })

	m.Apply(cfg)
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.applied != "" })
	m.Apply(cfg)
	time.Sleep(20 * time.Millisecond)
	calls := run.calls()
	if len(calls) != 2 {
		t.Fatalf("helpers run = %d, want setup and one apply", len(calls))
	}
	script := calls[1]
	for _, want := range []string{
		"wg syncconf wg-goploy",
		"PublicKey = " + keyB,
		"Endpoint = 203.0.113.7:51820",
		"AllowedIPs = 10.88.0.3/32",
		"ip addr add 10.88.0.2/16 dev wg-goploy",
		"--dport 8088 ! -i wg-goploy ! -o wg-goploy -j DROP",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("apply script lacks %q:\n%s", want, script)
		}
	}
}

// Runs the firewall part of the script against a fake iptables that keeps its rules in a file.
func TestFirewallRuleReplacesTheOneThatBlockedOutgoingMeshTraffic(t *testing.T) {
	const (
		oldRule = "DOCKER-USER -p tcp --dport 8088 ! -i wg-goploy -j DROP"
		newRule = "DOCKER-USER -p tcp --dport 8088 ! -i wg-goploy ! -o wg-goploy -j DROP"
		other   = "DOCKER-USER -s 192.0.2.1 -j DROP"
	)
	script := setupScript(DefaultPort)
	start := strings.Index(script, "old=")
	if start < 0 {
		t.Fatal("no firewall part in the setup script")
	}
	dir := t.TempDir()
	rules := filepath.Join(dir, "rules")
	bin := map[string]string{
		"chroot": "#!/bin/sh\nshift\nexec \"$@\"\n",
		"iptables": `#!/bin/sh
op=$1; shift
case $op in
-C) grep -Fxq -- "$*" "$RULES" ;;
-I) [ -z "$REFUSE" ] || exit 1; { echo "$*"; cat "$RULES"; } > "$RULES.new" && mv "$RULES.new" "$RULES" ;;
-D) n=$(grep -Fxn -m1 -- "$*" "$RULES" | cut -d: -f1); [ -n "$n" ] || exit 1
    sed "${n}d" "$RULES" > "$RULES.new" && mv "$RULES.new" "$RULES" ;;
esac
`,
	}
	for name, body := range bin {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func(before []string, env ...string) string {
		t.Helper()
		if err := os.WriteFile(rules, []byte(strings.Join(before, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ { // the script runs again every few minutes
			cmd := exec.Command("sh", "-c", "set -e\n"+script[start:])
			cmd.Env = append(os.Environ(), append(env, "PATH="+dir+":"+os.Getenv("PATH"), "RULES="+rules)...)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("script failed: %v\n%s", err, out)
			}
		}
		got, err := os.ReadFile(rules)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(got))
	}

	if got, want := run([]string{oldRule, other, oldRule}), newRule+"\n"+other; got != want {
		t.Errorf("after an update:\n%s\nwant:\n%s", got, want)
	}
	if got, want := run([]string{other}), newRule+"\n"+other; got != want {
		t.Errorf("on a new node:\n%s\nwant:\n%s", got, want)
	}
	// Without the new rule the old one must stay, or the port would be open to the internet.
	if got, want := run([]string{oldRule}, "REFUSE=1"), oldRule; got != want {
		t.Errorf("when the new rule cannot be added:\n%s\nwant:\n%s", got, want)
	}
}

func TestApplyScriptRefusesWhatCouldBreakOutOfTheScript(t *testing.T) {
	good := func() *goployv1.MeshConfig {
		return &goployv1.MeshConfig{
			Address: "10.88.0.2/16",
			Peers:   []*goployv1.MeshPeer{{NodeId: "node-b", PublicKey: keyB, Endpoint: "203.0.113.7:51820", MeshIp: "10.88.0.3"}},
		}
	}
	if _, err := applyScript(DefaultPort, good()); err != nil {
		t.Fatalf("valid config refused: %v", err)
	}
	cases := map[string]func(*goployv1.MeshConfig){
		"address":           func(c *goployv1.MeshConfig) { c.Address = "10.88.0.2/16; reboot" },
		"key":               func(c *goployv1.MeshConfig) { c.Peers[0].PublicKey = "not-a-key\nPEERS\nreboot" },
		"endpoint":          func(c *goployv1.MeshConfig) { c.Peers[0].Endpoint = "1.2.3.4:51820\nreboot" },
		"endpoint no port":  func(c *goployv1.MeshConfig) { c.Peers[0].Endpoint = "1.2.3.4" },
		"mesh ip":           func(c *goployv1.MeshConfig) { c.Peers[0].MeshIp = "10.88.0.3/32" },
		"mesh ip off range": func(c *goployv1.MeshConfig) { c.Peers[0].MeshIp = "192.168.1.1" },
		"node id":           func(c *goployv1.MeshConfig) { c.Peers[0].NodeId = "x\nPEERS" },
	}
	for name, mutate := range cases {
		c := good()
		mutate(c)
		if _, err := applyScript(DefaultPort, c); err == nil {
			t.Errorf("%s: bad value accepted", name)
		}
	}
}

func TestNilManagerIsANoOp(t *testing.T) {
	var m *Manager
	if k, p := m.Status(); k != "" || p != 0 {
		t.Fatalf("nil Status() = %q, %d", k, p)
	}
	m.Apply(&goployv1.MeshConfig{Address: "10.88.0.2/16"})
}
