// Package mesh keeps this node's side of the WireGuard mesh between GoPloy nodes.
//
// The agent runs in a container, so the interface is made on the host by a short-lived helper
// container with the host's network namespace. The private key stays on the host in
// /etc/goploy/wireguard; only the public key is reported to the master, which hands out the
// addresses and tells each node about the others.
package mesh

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"

	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

const (
	// Interface is the name of the WireGuard interface on the host.
	Interface = "wg-goploy"
	// DefaultPort is the UDP port the interface listens on.
	DefaultPort = 51820
	// HTTPPort is the Traefik entry point that takes traffic forwarded by other nodes.
	HTTPPort = 8088

	keyDir = "/host/etc/goploy/wireguard"

	// retryEvery is how long to wait before trying again to set up a node that could not join.
	retryEvery = 2 * time.Minute
	// reapplyEvery is how often an unchanged configuration is applied again, which brings the
	// interface back if something on the host removed it.
	reapplyEvery  = 5 * time.Minute
	helperTimeout = 60 * time.Second
)

// Runner runs a shell command in a privileged helper container on the host and waits for it.
type Runner interface {
	RunHostHelperWait(ctx context.Context, helperNamePrefix string, shellCmd string) (string, int, error)
}

// Manager sets up the mesh interface and keeps its peers in step with what the master sends.
type Manager struct {
	run  Runner
	port int

	mu        sync.Mutex
	publicKey string
	busy      bool
	nextSetup time.Time
	applied   string
	appliedAt time.Time
}

// New returns a manager whose interface listens on port, or DefaultPort when port is 0.
func New(run Runner, port int) *Manager {
	if port <= 0 || port > 65535 {
		port = DefaultPort
	}
	return &Manager{run: run, port: port}
}

// Status returns the public key and port to report in the heartbeat. The key is empty until the
// node has joined; the first call, and a call after a failed attempt has waited long enough,
// starts the setup in the background.
func (m *Manager) Status() (string, int) {
	if m == nil {
		return "", 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.publicKey == "" && !m.busy && !time.Now().Before(m.nextSetup) {
		m.busy = true
		go m.setup()
	}
	if m.publicKey == "" {
		return "", 0
	}
	return m.publicKey, m.port
}

func (m *Manager) setup() {
	ctx, cancel := context.WithTimeout(context.Background(), helperTimeout)
	defer cancel()
	out, code, err := m.run.RunHostHelperWait(ctx, "goploy-mesh-setup", setupScript(m.port)+"\n"+`echo "GOPLOY_MESH_PUBKEY $(wg pubkey < `+keyDir+`/private.key)"`)
	key := ""
	if err == nil && code == 0 {
		key = parsePublicKey(out)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.busy = false
	if key == "" {
		m.nextSetup = time.Now().Add(retryEvery)
		log.Printf("[goploy-agent] mesh: this node cannot join the mesh yet (exit %d, %v): %s", code, err, lastLines(out))
		return
	}
	m.publicKey = key
	log.Printf("[goploy-agent] mesh: interface %s is up on UDP port %d", Interface, m.port)
}

// Apply brings the interface in line with cfg. It returns at once; the work runs in the
// background, and a configuration that was applied lately is not applied again.
func (m *Manager) Apply(cfg *goployv1.MeshConfig) {
	if m == nil || cfg == nil {
		return
	}
	script, err := applyScript(m.port, cfg)
	if err != nil {
		log.Printf("[goploy-agent] mesh: ignoring the configuration from the master: %v", err)
		return
	}
	sum := sha256.Sum256([]byte(script))
	digest := hex.EncodeToString(sum[:])

	m.mu.Lock()
	if m.publicKey == "" || m.busy || (digest == m.applied && time.Since(m.appliedAt) < reapplyEvery) {
		m.mu.Unlock()
		return
	}
	m.busy = true
	m.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), helperTimeout)
		defer cancel()
		out, code, err := m.run.RunHostHelperWait(ctx, "goploy-mesh-apply", script)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.busy = false
		if err != nil || code != 0 {
			log.Printf("[goploy-agent] mesh: applying the configuration failed (exit %d, %v): %s", code, err, lastLines(out))
			return
		}
		if digest != m.applied {
			log.Printf("[goploy-agent] mesh: %s is %s with %d peer(s)", Interface, cfg.GetAddress(), len(cfg.GetPeers()))
		}
		m.applied = digest
		m.appliedAt = time.Now()
	}()
}

// setupScript makes the key and the interface when they are missing, and checks that Traefik
// takes mesh traffic: without the entry point, other nodes would forward requests nobody answers.
func setupScript(port int) string {
	return fmt.Sprintf(`set -e
d=%[1]s
mkdir -p "$d"
chmod 700 "$d"
if [ ! -s "$d/private.key" ]; then
  (umask 077 && wg genkey > "$d/private.key.tmp" && mv "$d/private.key.tmp" "$d/private.key")
fi
ip link show %[2]s >/dev/null 2>&1 || ip link add %[2]s type wireguard
wg set %[2]s private-key "$d/private.key" listen-port %[3]d
ip link set %[2]s mtu 1420 up
if ! grep -Eq '^[[:space:]]+mesh:' /host/etc/goploy/traefik/traefik.yml; then
  echo "Traefik has no mesh entry point in /etc/goploy/traefik/traefik.yml"
  exit 3
fi
if ! docker port goploy-traefik %[4]d/tcp >/dev/null 2>&1; then
  echo "goploy-traefik does not publish port %[4]d"
  exit 3
fi
# Mesh requests may arrive only through the mesh. Traefik's own requests to other nodes leave
# through it on the same port, so they must pass too; the rule without "! -o" dropped them.
old="DOCKER-USER -p tcp --dport %[4]d ! -i %[2]s -j DROP"
rule="DOCKER-USER -p tcp --dport %[4]d ! -i %[2]s ! -o %[2]s -j DROP"
if chroot /host sh -c "iptables -C $rule 2>/dev/null || iptables -I $rule"; then
  chroot /host sh -c "while iptables -D $old 2>/dev/null; do :; done"
else
  echo "warning: could not add the firewall rule for port %[4]d"
fi`,
		keyDir, Interface, port, HTTPPort)
}

var (
	endpointRe = regexp.MustCompile(`^[A-Za-z0-9.:\[\]-]+$`)
	nodeIDRe   = regexp.MustCompile(`^[A-Za-z0-9._-]*$`)
)

func validKey(k string) bool {
	b, err := base64.StdEncoding.DecodeString(k)
	return err == nil && len(b) == 32
}

// applyScript renders the helper script for cfg. Everything from the master is checked before it
// goes into the script.
func applyScript(port int, cfg *goployv1.MeshConfig) (string, error) {
	ip, ipnet, err := net.ParseCIDR(cfg.GetAddress())
	if err != nil || ip.To4() == nil {
		return "", fmt.Errorf("bad mesh address %q", cfg.GetAddress())
	}
	ones, _ := ipnet.Mask.Size()
	addr := fmt.Sprintf("%s/%d", ip.String(), ones)

	var peers strings.Builder
	for _, p := range cfg.GetPeers() {
		peerIP := net.ParseIP(p.GetMeshIp())
		if !validKey(p.GetPublicKey()) || peerIP == nil || peerIP.To4() == nil || !ipnet.Contains(peerIP) ||
			!endpointRe.MatchString(p.GetEndpoint()) || !nodeIDRe.MatchString(p.GetNodeId()) {
			return "", fmt.Errorf("bad mesh peer %q", p.GetNodeId())
		}
		if _, _, err := net.SplitHostPort(p.GetEndpoint()); err != nil {
			return "", fmt.Errorf("bad endpoint of mesh peer %q", p.GetNodeId())
		}
		fmt.Fprintf(&peers, "\n# %s\n[Peer]\nPublicKey = %s\nEndpoint = %s\nAllowedIPs = %s/32\nPersistentKeepalive = 25\n",
			p.GetNodeId(), p.GetPublicKey(), p.GetEndpoint(), peerIP.String())
	}

	return setupScript(port) + fmt.Sprintf(`
conf=$(mktemp)
trap 'rm -f "$conf"' EXIT
{
  printf '[Interface]\nPrivateKey = %%s\nListenPort = %[3]d\n' "$(cat "$d/private.key")"
  cat <<'PEERS'
%[4]s
PEERS
} > "$conf"
wg syncconf %[1]s "$conf"
if ! ip -4 -o addr show dev %[1]s | grep -q " %[2]s "; then
  ip -4 addr flush dev %[1]s
  ip addr add %[2]s dev %[1]s
fi
ip link set %[1]s up`, Interface, addr, port, peers.String()), nil
}

func parsePublicKey(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "GOPLOY_MESH_PUBKEY "); ok {
			if k := strings.TrimSpace(rest); validKey(k) {
				return k
			}
		}
	}
	return ""
}

func lastLines(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) > 3 {
		lines = lines[len(lines)-3:]
	}
	return strings.Join(lines, " | ")
}
