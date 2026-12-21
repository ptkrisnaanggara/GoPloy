// Package main provides the entrypoint for goploy-agent.
// goploy-agent runs as a daemon on every worker and edge node. It initiates an outbound
// gRPC connection to goploy-server, registers node specifications, sends periodic health/resource
// telemetry heartbeats, and receives deployment, terminal exec, and container action tasks.
package main

import (
	"context"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ptkrisnaanggara/goploy/agent/internal/daemon"
	"github.com/ptkrisnaanggara/goploy/agent/internal/mesh"
)

// getEnv retrieves an environment variable with a default fallback.
func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

// metricsInterval parses GOPLOY_METRICS_INTERVAL duration, defaulting to 3 seconds.
func metricsInterval() time.Duration {
	const fallback = 3 * time.Second
	raw := getEnv("GOPLOY_METRICS_INTERVAL", "")
	if raw == "" {
		return fallback
	}
	interval, err := time.ParseDuration(raw)
	if err != nil || interval <= 0 {
		log.Printf("[goploy-agent] invalid GOPLOY_METRICS_INTERVAL %q, using %s", raw, fallback)
		return fallback
	}
	return interval
}

// detectPublicIP probes external echo services to determine this node's public IP address.
// This is used for wildcard DNS routing (e.g., sslip.io) and external browser access.
func detectPublicIP() string {
	endpoints := []string{
		"https://ifconfig.co",
		"https://api.ipify.org",
		"https://icanhazip.com",
	}
	client := &http.Client{Timeout: 3 * time.Second}
	for _, ep := range endpoints {
		resp, err := client.Get(ep)
		if err != nil {
			continue
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err == nil && resp.StatusCode == http.StatusOK {
			ip := strings.TrimSpace(string(body))
			if parsed := net.ParseIP(ip); parsed != nil && !parsed.IsLoopback() {
				return ip
			}
		}
	}
	return ""
}

// detectPrivateIP discovers the node's local IPv4 address by probing a route or inspecting interfaces.
func detectPrivateIP() string {
	// Try establishing a UDP connection to determine preferred outbound interface
	conn, err := net.Dial("udp", "1.1.1.1:80")
	if err == nil {
		defer conn.Close()
		localAddr, ok := conn.LocalAddr().(*net.UDPAddr)
		if ok && localAddr.IP != nil && !localAddr.IP.IsLoopback() {
			if ip4 := localAddr.IP.To4(); ip4 != nil {
				return ip4.String()
			}
		}
	}

	// Fallback to scanning network interfaces
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				var ip net.IP
				switch v := addr.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
				}
				if ip == nil || ip.IsLoopback() {
					continue
				}
				if ip4 := ip.To4(); ip4 != nil {
					return ip4.String()
				}
			}
		}
	}
	return ""
}

// Agent configuration default values.
const (
	DefaultMasterServerAddr = "127.0.0.1:50051"
	DefaultRole             = "worker"
	DefaultStateFile        = "/tmp/goploy-agent.json"
)

// main initializes daemon configuration, probes networking, and starts the agent worker process.
func main() {
	defaultHost, _ := os.Hostname()
	if defaultHost == "" {
		defaultHost = "goploy-worker"
	}

	serverAddr := getEnv("GOPLOY_MASTER_URL", getEnv("GOPLOY_SERVER_ADDR", DefaultMasterServerAddr))
	masterURL := flag.String("master-url", serverAddr, "Master gRPC server address (host:port)")
	enrollToken := flag.String("token", getEnv("GOPLOY_ENROLL_TOKEN", ""), "One-time enrollment token from the console install command")
	nodeName := flag.String("node-name", getEnv("GOPLOY_NODE_NAME", defaultHost), "Human-readable name for this node")
	role := flag.String("role", getEnv("GOPLOY_NODE_ROLE", DefaultRole), "Node role: leader or worker")
	ipAddress := flag.String("ip-address", getEnv("GOPLOY_IP_ADDRESS", getEnv("GOPLOY_PRIVATE_IP", "")), "Node IP address")
	publicIP := flag.String("public-ip", getEnv("GOPLOY_PUBLIC_IP", ""), "Public IP address (optional)")
	stateFile := flag.String("state-file", getEnv("GOPLOY_STATE_FILE", DefaultStateFile), "Path to persist local agent registration state")
	caFingerprint := flag.String("ca-fingerprint", getEnv("GOPLOY_CA_FINGERPRINT", ""), "SHA-256 fingerprint of the master CA (from the console install command)")
	bootstrapDir := flag.String("bootstrap-dir", getEnv("GOPLOY_BOOTSTRAP_DIR", ""), "Directory with ca.crt and enroll-token shared by a co-located master")
	heartbeatInterval := flag.Duration("interval", metricsInterval(), "Heartbeat and metrics interval")
	meshDisabled := flag.Bool("mesh-disabled", getEnv("GOPLOY_MESH_DISABLED", "") == "true", "Keep this node out of the WireGuard mesh between nodes")
	meshPort := flag.Int("mesh-port", meshPortFromEnv(), "UDP port of the WireGuard mesh interface")

	flag.Parse()

	if *publicIP == "" {
		if detected := detectPublicIP(); detected != "" {
			log.Printf("[goploy-agent] auto-detected public IP: %s", detected)
			*publicIP = detected
		} else {
			log.Printf("[goploy-agent] public IP auto-detection failed")
		}
	}

	if *ipAddress == "" || *ipAddress == "127.0.0.1" {
		if priv := detectPrivateIP(); priv != "" {
			log.Printf("[goploy-agent] auto-detected private IP: %s", priv)
			*ipAddress = priv
		} else if *publicIP != "" {
			*ipAddress = *publicIP
		} else {
			*ipAddress = "127.0.0.1"
		}
	}

	log.Printf("[goploy-agent] starting agent daemon (node: %s, role: %s, master: %s, ip: %s, public_ip: %s)...", *nodeName, *role, *masterURL, *ipAddress, *publicIP)

	cfg := daemon.Config{
		MasterURL:         *masterURL,
		EnrollToken:       *enrollToken,
		NodeName:          *nodeName,
		Role:              *role,
		IPAddress:         *ipAddress,
		PublicIP:          *publicIP,
		StateFile:         *stateFile,
		HeartbeatInterval: *heartbeatInterval,
		CAFingerprint:     *caFingerprint,
		BootstrapDir:      *bootstrapDir,
		MeshDisabled:      *meshDisabled,
		MeshPort:          *meshPort,
	}

	d, err := daemon.New(cfg)
	if err != nil {
		log.Fatalf("[goploy-agent] failed to initialize daemon: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := d.Run(ctx); err != nil {
		log.Printf("[goploy-agent] daemon stopped with notice: %v", err)
	}

	log.Println("[goploy-agent] process exited cleanly")
}

// meshPortFromEnv parses GOPLOY_MESH_PORT, defaulting to the standard WireGuard port.
func meshPortFromEnv() int {
	raw := getEnv("GOPLOY_MESH_PORT", "")
	if raw == "" {
		return mesh.DefaultPort
	}
	p, err := strconv.Atoi(raw)
	if err != nil || p <= 0 || p > 65535 {
		log.Printf("[goploy-agent] invalid GOPLOY_MESH_PORT %q, using %d", raw, mesh.DefaultPort)
		return mesh.DefaultPort
	}
	return p
}
