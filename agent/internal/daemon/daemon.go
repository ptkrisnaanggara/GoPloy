package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/filters"
	"github.com/ptkrisnaanggara/goploy/agent/internal/buildinfo"
	"github.com/ptkrisnaanggara/goploy/agent/internal/client"
	"github.com/ptkrisnaanggara/goploy/agent/internal/deploy"
	"github.com/ptkrisnaanggara/goploy/agent/internal/docker"
	"github.com/ptkrisnaanggara/goploy/agent/internal/mesh"
	"github.com/ptkrisnaanggara/goploy/agent/internal/metrics"
	"github.com/ptkrisnaanggara/goploy/agent/internal/placeholder"
	"github.com/ptkrisnaanggara/goploy/agent/internal/traefik"
	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Config defines agent startup configuration including master connection parameters,
// node metadata, and heartbeat polling intervals.
type Config struct {
	MasterURL         string
	EnrollToken       string
	NodeName          string
	Role              string
	IPAddress         string
	PublicIP          string
	StateFile         string
	HeartbeatInterval time.Duration
	// CAFingerprint pins the master CA (hex SHA-256); required for first enrollment.
	CAFingerprint string
	// BootstrapDir optionally holds ca.crt and enroll-token written by a co-located master.
	BootstrapDir string
	// MeshDisabled keeps the node out of the WireGuard mesh between nodes.
	MeshDisabled bool
	// MeshPort is the UDP port of the mesh interface; 0 means mesh.DefaultPort.
	MeshPort int
}

// State represents persistent node identity and credentials stored on disk
// so the agent can reconnect without re-enrolling from scratch.
type State struct {
	NodeID        string `json:"node_id"`
	CertPEM       string `json:"cert_pem"`
	KeyPEM        string `json:"key_pem"`
	CAFingerprint string `json:"ca_fingerprint"`
	// EnrolledWith is the hash of the last enrollment token spent, so a fresh token triggers re-enrollment.
	EnrolledWith string `json:"enrolled_with"`
}

// Daemon supervises worker node operations: registration handshake,
// periodic resource metric collection, and gRPC task stream processing.
type Daemon struct {
	cfg             Config
	grpcCli         *client.Client
	dockerCli       *docker.Client
	confirmed       bool // the master has acknowledged a heartbeat from this build
	collector       *metrics.Collector
	executor        *deploy.Executor
	mu              sync.RWMutex
	streamMu        sync.Mutex // Serializes gRPC stream writes to prevent HTTP/2 race conditions
	deployMu        sync.Mutex
	activeDeploys   map[string]context.CancelFunc
	state           State
	containerEvents containerEventQueue
	placeholder     *placeholder.Page
	mesh            *mesh.Manager
}

func (d *Daemon) registerActiveDeploy(depID string, cancel context.CancelFunc) {
	if depID == "" || cancel == nil {
		return
	}
	d.deployMu.Lock()
	defer d.deployMu.Unlock()
	if d.activeDeploys == nil {
		d.activeDeploys = make(map[string]context.CancelFunc)
	}
	d.activeDeploys[depID] = cancel
}

// activeDeploymentIDs returns the deployments whose executor is running on this agent.
func (d *Daemon) activeDeploymentIDs() []string {
	d.deployMu.Lock()
	defer d.deployMu.Unlock()
	ids := make([]string, 0, len(d.activeDeploys))
	for id := range d.activeDeploys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// defaultShutdownGrace is how long a stopping agent lets running deployments finish. The agent
// container's stop_grace_period must be longer, or Docker kills it first.
const defaultShutdownGrace = 5 * time.Minute

func shutdownGrace() time.Duration {
	if v := os.Getenv("GOPLOY_SHUTDOWN_GRACE"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= 0 {
			return d
		}
	}
	return defaultShutdownGrace
}

// waitForDeploys blocks until no deployment is running on this agent, or grace has passed.
// Without it, stopping the agent (for an update) kills a build or deploy halfway.
func (d *Daemon) waitForDeploys(grace time.Duration) {
	deadline := time.Now().Add(grace)
	logged := false
	for len(d.activeDeploymentIDs()) > 0 {
		if !time.Now().Before(deadline) {
			log.Printf("[goploy-agent] shutdown grace over, leaving deployments %v to be reconciled by master", d.activeDeploymentIDs())
			return
		}
		if !logged {
			log.Printf("[goploy-agent] waiting up to %v for deployments to finish: %v", grace, d.activeDeploymentIDs())
			logged = true
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// traefikDynamicDir is where the executor writes route files.
func traefikDynamicDir() string {
	if dir := os.Getenv("GOPLOY_TRAEFIK_DYNAMIC_DIR"); dir != "" {
		return dir
	}
	return "/etc/goploy/traefik/dynamic"
}

func (d *Daemon) unregisterActiveDeploy(depID string) {
	if depID == "" {
		return
	}
	d.deployMu.Lock()
	defer d.deployMu.Unlock()
	delete(d.activeDeploys, depID)
}

func (d *Daemon) cancelActiveDeploy(depID string) bool {
	if depID == "" {
		return false
	}
	d.deployMu.Lock()
	cancel, ok := d.activeDeploys[depID]
	d.deployMu.Unlock()
	if ok && cancel != nil {
		cancel()
		return true
	}
	return false
}

// New initializes the agent Daemon, connecting to local Docker engine and preparing gRPC client stubs.
func New(cfg Config) (*Daemon, error) {
	if cfg.HeartbeatInterval <= 0 {
		cfg.HeartbeatInterval = 3 * time.Second
	}
	if cfg.Role == "" {
		cfg.Role = "worker"
	}
	if cfg.BootstrapDir == "" {
		cfg.BootstrapDir = defaultBootstrapDir()
	}

	dockerCli, err := docker.New()
	if err != nil {
		log.Printf("[goploy-agent] warning: docker client initialization failed (%v); continuing without docker", err)
	}

	d := &Daemon{
		cfg:           cfg,
		dockerCli:     dockerCli,
		collector:     metrics.NewCollector(),
		executor:      deploy.NewExecutor(dockerCli),
		placeholder:   placeholder.New(),
		activeDeploys: make(map[string]context.CancelFunc),
	}

	if dockerCli != nil && !cfg.MeshDisabled {
		d.mesh = mesh.New(dockerCli, cfg.MeshPort)
	}

	d.loadState()
	if err := d.initClient(); err != nil {
		return nil, err
	}
	return d, nil
}

// initClient builds the master client pinned to the best known CA fingerprint and installs the stored certificate.
func (d *Daemon) initClient() error {
	fp := d.cfg.CAFingerprint
	if fp == "" {
		fp = d.state.CAFingerprint
	}
	if fp == "" {
		fp = d.bootstrapFingerprint()
	}
	cli, err := client.New(client.Config{ServerAddr: d.cfg.MasterURL, CAFingerprint: fp})
	if err != nil {
		return fmt.Errorf("failed to initialize grpc client: %w", err)
	}
	if d.state.CertPEM != "" {
		if pair, _, err := client.LoadKeyPair(d.state.CertPEM, d.state.KeyPEM); err == nil {
			cli.SetCertificate(pair)
		}
	}
	d.grpcCli = cli
	return nil
}

// loadState reads persistent node ID and auth token from the state file on disk.
func (d *Daemon) loadState() {
	if d.cfg.StateFile == "" {
		return
	}
	data, err := os.ReadFile(d.cfg.StateFile)
	if err != nil {
		return
	}
	var s State
	if err := json.Unmarshal(data, &s); err == nil && s.NodeID != "" {
		d.state = s
		log.Printf("[goploy-agent] loaded existing state: node_id=%s", s.NodeID)
	}
}

// saveState persists node ID and auth token to disk to survive agent restarts.
func (d *Daemon) saveState() error {
	if d.cfg.StateFile == "" {
		return nil
	}
	dir := filepath.Dir(d.cfg.StateFile)
	if dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	data, err := json.MarshalIndent(d.state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(d.cfg.StateFile, data, 0o600)
}

// EnsureRegistered performs handshake with Master and refreshes node specs.
func (d *Daemon) EnsureRegistered(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	sysInfo := d.collector.GetSystemInfo(ctx)
	dockerVer := "unknown"
	if d.dockerCli != nil {
		if ver, err := d.dockerCli.Version(ctx); err == nil {
			dockerVer = ver
		}
	}

	req := &goployv1.RegisterNodeRequest{
		Name:          d.cfg.NodeName,
		IpAddress:     d.cfg.IPAddress,
		PublicIp:      d.cfg.PublicIP,
		Role:          d.cfg.Role,
		CpuTotalCores: sysInfo.TotalCPUs,
		MemoryTotalMb: sysInfo.TotalMemoryMB,
		DiskTotalGb:   sysInfo.TotalDiskGB,
		DockerVersion: dockerVer,
		Os:            sysInfo.OS,
		KernelVersion: sysInfo.KernelVersion,
		IngressStatus: d.ingressStatus(ctx),
	}

	if err := d.ensureCertificate(ctx); err != nil {
		return err
	}
	req.NodeId = d.state.NodeID

	log.Printf("[goploy-agent] registering node %s with master %s...", d.state.NodeID, d.cfg.MasterURL)
	resp, err := d.grpcCli.RegisterNode(ctx, req)
	if status.Code(err) == codes.Unauthenticated {
		// Revoked, superseded or expired certificate: a fresh enrollment token is the way back in.
		if d.hasUnspentToken() {
			d.state.CertPEM = ""
			if err := d.ensureCertificate(ctx); err != nil {
				return err
			}
			req.NodeId = d.state.NodeID
			resp, err = d.grpcCli.RegisterNode(ctx, req)
		}
	}
	if err != nil {
		return fmt.Errorf("node registration failed: %w", err)
	}

	log.Printf("[goploy-agent] node registered successfully: id=%s status=%s", resp.GetNodeId(), resp.GetStatus())
	return nil
}

// Run starts the agent daemon loops (heartbeat & docker events) until ctx is cancelled.
func (d *Daemon) Run(ctx context.Context) error {
	if err := d.EnsureRegistered(ctx); err != nil {
		return fmt.Errorf("initial registration failed: %w", err)
	}

	// Start docker events watcher, background telemetry poller & periodic pruner if docker is present
	if d.dockerCli != nil {
		go d.watchDockerEvents(ctx)
		go d.pollTelemetry(ctx)
		go d.startPeriodicPruner(ctx)
	}

	if os.Getenv("GOPLOY_INGRESS") != "disabled" {
		go d.servePlaceholder(ctx)
	}

	// Start bi-directional task streaming loop with master
	go d.listenTasks(ctx)
	go d.renewLoop(ctx)

	log.Printf("[goploy-agent] starting heartbeat loop (interval: %v)...", d.cfg.HeartbeatInterval)
	ticker := time.NewTicker(d.cfg.HeartbeatInterval)
	defer ticker.Stop()

	// Initial heartbeat immediately
	d.sendHeartbeat(ctx)

	for {
		select {
		case <-ctx.Done():
			log.Println("[goploy-agent] stopping daemon...")
			d.waitForDeploys(shutdownGrace())
			return d.Close()
		case <-ticker.C:
			d.sendHeartbeat(ctx)
		}
	}
}

// pollTelemetry runs in the background to update cached container resource metrics.
func (d *Daemon) pollTelemetry(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	// Initial collection in background
	_, _ = d.dockerCli.UpdateCachedTelemetry(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = d.dockerCli.UpdateCachedTelemetry(ctx)
		}
	}
}

// ingressStatus reports whether Traefik is serving this node: "active" while goploy-traefik runs,
// "disabled" for a worker installed with --no-traefik (GOPLOY_INGRESS=disabled), otherwise
// "degraded" (Traefik missing, stopped or restarting, e.g. ports 80/443 already taken).
// It returns "" when Docker is unavailable so the master keeps its last known value.
func (d *Daemon) ingressStatus(ctx context.Context) string {
	if d.dockerCli == nil {
		return ""
	}
	all, err := d.dockerCli.ListContainers(ctx, true)
	if err != nil {
		return ""
	}
	return IngressStatusFromContainers(all, os.Getenv("GOPLOY_INGRESS") == "disabled")
}

// IngressStatusFromContainers derives the ingress state from the node's containers.
func IngressStatusFromContainers(all []types.Container, disabled bool) string {
	for _, c := range all {
		for _, n := range c.Names {
			if strings.TrimPrefix(n, "/") == "goploy-traefik" && c.State == "running" {
				return "active"
			}
		}
	}
	if disabled {
		return "disabled"
	}
	return "degraded"
}

// sendHeartbeat transmits node health, resource utilization (CPU, memory, disk, network),
// and active container states to the master server.
func (d *Daemon) sendHeartbeat(ctx context.Context) {
	snap := d.collector.Collect(ctx)

	d.mu.RLock()
	nodeID := d.state.NodeID
	d.mu.RUnlock()

	var containers []*goployv1.ContainerTelemetry
	if d.dockerCli != nil {
		containers = d.dockerCli.GetCachedTelemetry()
	}

	// Snapshot the active deployments before listing containers: a deployment missing from the
	// active list has then finished before the container list below was taken.
	activeDeployments := d.activeDeploymentIDs()
	var deploymentContainers []*goployv1.DeploymentContainerState
	reportsDeployments := false
	if d.dockerCli != nil {
		if states, err := d.dockerCli.DeploymentContainerStates(ctx, traefikDynamicDir()); err == nil {
			deploymentContainers = states
			reportsDeployments = true
		}
	}

	pendingEvents := d.containerEvents.drain()

	req := &goployv1.HeartbeatRequest{
		NodeId:        nodeID,
		CpuPercent:    snap.CPUPercent,
		MemoryUsedMb:  snap.MemoryUsedMB,
		DiskUsedGb:    snap.DiskUsedGB,
		NetworkRxKbps: snap.NetworkRxKBps,
		NetworkTxKbps: snap.NetworkTxKBps,
		UptimeSeconds: snap.UptimeSeconds,
		Timestamp:     snap.Timestamp,
		Containers:    containers,
		IngressStatus: d.ingressStatus(ctx),

		AgentCommit:    buildinfo.Commit,
		AgentChannel:   buildinfo.Channel,
		AgentBuildTime: buildinfo.BuildTime,

		ContainerEvents: pendingEvents,

		ReportsDeployments:   reportsDeployments,
		ActiveDeploymentIds:  activeDeployments,
		DeploymentContainers: deploymentContainers,
	}
	meshKey, meshPort := d.mesh.Status()
	req.MeshPublicKey = meshKey
	req.MeshListenPort = int32(meshPort)

	// Dedicated RPC context with 5s timeout
	rpcCtx, rpcCancel := context.WithTimeout(ctx, 5*time.Second)
	defer rpcCancel()

	resp, err := d.grpcCli.Heartbeat(rpcCtx, req)
	if err != nil {
		d.containerEvents.requeue(pendingEvents)
		if !errors.Is(err, context.Canceled) {
			log.Printf("[goploy-agent] warning: heartbeat failed: %v", err)
		}
		if status.Code(err) == codes.Unauthenticated || status.Code(err) == codes.NotFound {
			log.Printf("[goploy-agent] heartbeat unauthenticated/not found, re-registering with master...")
			_ = d.EnsureRegistered(ctx)
		}
		return
	}

	if !resp.GetAcknowledged() {
		d.containerEvents.requeue(pendingEvents)
		log.Printf("[goploy-agent] warning: heartbeat not acknowledged by master")
		return
	}
	d.confirmBuild()
	d.mesh.Apply(resp.GetMesh())
}

// confirmBuild leaves a note on the host that this build reached the master. The node's updater
// waits for it before it trusts an update, and rolls back when it never comes.
func (d *Daemon) confirmBuild() {
	if d.confirmed || d.cfg.StateFile == "" || buildinfo.Commit == "" {
		return
	}
	if err := writeBuildConfirmation(filepath.Dir(d.cfg.StateFile), buildinfo.Commit); err != nil {
		log.Printf("[goploy-agent] warning: could not record build confirmation: %v", err)
		return
	}
	d.confirmed = true
}

func writeBuildConfirmation(dir, commit string) error {
	return os.WriteFile(filepath.Join(dir, "ota-confirmed"), []byte(commit+"\n"), 0o644)
}

// watchDockerEvents subscribes to the Docker daemon event bus to monitor container lifecycle changes.
// It resubscribes after a stream error: an OOM kill that happens while it is down would be lost.
func (d *Daemon) watchDockerEvents(ctx context.Context) {
	for ctx.Err() == nil {
		d.consumeDockerEvents(ctx)
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}

func (d *Daemon) consumeDockerEvents(ctx context.Context) {
	eventsChan, errChan := d.dockerCli.Events(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case err := <-errChan:
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("[goploy-agent] docker event stream warning: %v", err)
			}
			return
		case event := <-eventsChan:
			if event.Action == "die" || event.Action == "oom" || event.Action == "start" {
				log.Printf("[goploy-agent] docker event: %s on container %s", event.Action, event.Actor.ID[:12])
			}
			if event.Action == "die" || event.Action == "start" {
				d.syncReplicaRouting(ctx, event.Actor.Attributes)
			}
			if event.Action == "oom" {
				d.containerEvents.push(&goployv1.ContainerEvent{
					ContainerName: event.Actor.Attributes["name"],
					Kind:          "oom",
					Timestamp:     event.Time,
				})
			}
		}
	}
}

// syncReplicaRouting keeps a multi-replica service's load balancer in step with which replicas
// run: a replica that died (docker kill, crash) stops receiving requests until it runs again.
func (d *Daemon) syncReplicaRouting(ctx context.Context, attrs map[string]string) {
	serviceName, depID := attrs["goploy.service.name"], attrs["goploy.deployment.id"]
	if attrs["goploy.replica.index"] == "" || serviceName == "" || depID == "" {
		return
	}
	all, err := d.dockerCli.ListContainers(ctx, true)
	if err != nil {
		return
	}
	var names []string
	running := map[string]bool{}
	for _, c := range all {
		if c.Labels["goploy.deployment.id"] != depID || c.Labels["goploy.replica.index"] == "" || len(c.Names) == 0 {
			continue
		}
		name := strings.TrimPrefix(c.Names[0], "/")
		names = append(names, name)
		running[name] = c.State == "running"
	}
	sort.Strings(names)
	dynamicDir := os.Getenv("GOPLOY_TRAEFIK_DYNAMIC_DIR")
	if dynamicDir == "" {
		dynamicDir = "/etc/goploy/traefik/dynamic"
	}
	wrote, err := traefik.SyncServerHosts(dynamicDir, serviceName, names, func(h string) bool { return running[h] })
	if err != nil {
		log.Printf("[goploy-agent] replica routing sync for %s failed: %v", serviceName, err)
	} else if wrote {
		log.Printf("[goploy-agent] replica routing for %s updated after %s on %s", serviceName, attrs["name"], depID)
	}
}

// Close gracefully closes the Docker engine and gRPC connections.
func (d *Daemon) Close() error {
	if d.dockerCli != nil {
		_ = d.dockerCli.Close()
	}
	if d.grpcCli != nil {
		return d.grpcCli.Close()
	}
	return nil
}

// listenTasks maintains a persistent bi-directional gRPC stream to receive master commands
// (deployments, exec commands, container stop/start/restart, logs).
func (d *Daemon) listenTasks(ctx context.Context) {
	reconnectAttempts := 0
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		d.mu.RLock()
		nodeID := d.state.NodeID
		d.mu.RUnlock()

		if nodeID == "" {
			time.Sleep(1 * time.Second)
			continue
		}

		log.Printf("[goploy-agent] connecting to master task stream (node: %s)...", nodeID)
		stream, err := d.grpcCli.AgentClient().StreamTasks(ctx)
		if err != nil {
			backoff := time.Duration(1<<reconnectAttempts) * time.Second
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
			jitter := time.Duration(time.Now().UnixNano()%1000) * time.Millisecond
			sleepDuration := backoff + jitter
			reconnectAttempts++

			if !errors.Is(err, context.Canceled) {
				log.Printf("[goploy-agent] warning: failed to connect task stream: %v (retrying in %v)", err, sleepDuration)
			}
			if status.Code(err) == codes.Unauthenticated {
				log.Printf("[goploy-agent] task stream unauthenticated, re-registering with master...")
				_ = d.EnsureRegistered(ctx)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(sleepDuration):
				continue
			}
		}

		reconnectAttempts = 0

		// Initial greeting/handshake
		_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
			TaskId: "handshake",
			NodeId: nodeID,
		})

		log.Printf("[goploy-agent] task stream established with master")

		for {
			task, err := stream.Recv()
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					log.Printf("[goploy-agent] task stream interrupted: %v (reconnecting...)", err)
				}
				if status.Code(err) == codes.Unauthenticated {
					log.Printf("[goploy-agent] task stream session unauthenticated, re-registering with master...")
					_ = d.EnsureRegistered(ctx)
				}
				break
			}

			if task == nil {
				continue
			}

			go d.handleTask(ctx, stream, task)
		}
	}
}

// sendTaskResult thread-safely sends a task result or log chunk over the gRPC stream.
func (d *Daemon) sendTaskResult(stream goployv1.AgentService_StreamTasksClient, res *goployv1.AgentTaskResult) error {
	d.streamMu.Lock()
	defer d.streamMu.Unlock()
	return stream.Send(res)
}

// errString extracts error message text safely handling nil errors.
func errString(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

// handleTask dispatches an incoming task from master to the appropriate executor subsystem.
func (d *Daemon) handleTask(ctx context.Context, stream goployv1.AgentService_StreamTasksClient, task *goployv1.MasterTask) {
	taskID := task.GetTaskId()
	d.mu.RLock()
	nodeID := d.state.NodeID
	d.mu.RUnlock()

	sendDeployLog := func(chunk *goployv1.DeployLogChunk) {
		_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
			TaskId: taskID,
			NodeId: nodeID,
			Result: &goployv1.AgentTaskResult_DeployLog{
				DeployLog: chunk,
			},
		})
	}

	switch t := task.GetTask().(type) {
	case *goployv1.MasterTask_Deploy:
		deployReq := t.Deploy
		depKey := deployReq.GetDeploymentId()
		if depKey == "" {
			depKey = taskID
		}
		// A deploy outlives a shutdown signal so it can finish (see waitForDeploys); only an
		// explicit cancel-deploy stops it.
		deployCtx, deployCancel := context.WithCancel(context.WithoutCancel(ctx))
		d.registerActiveDeploy(depKey, deployCancel)
		defer func() {
			d.unregisterActiveDeploy(depKey)
			deployCancel()
		}()

		log.Printf("[goploy-agent] executing deploy task %s for service %s", taskID, deployReq.GetServiceName())
		if err := d.executor.ExecuteDeployWithCallback(deployCtx, deployReq, sendDeployLog); err != nil {
			if errors.Is(err, context.Canceled) || deployCtx.Err() != nil {
				log.Printf("[goploy-agent] deploy task %s cancelled cleanly", depKey)
				return
			}
			sendDeployLog(&goployv1.DeployLogChunk{
				DeploymentId: deployReq.GetDeploymentId(),
				Step:         "Error",
				Message:      fmt.Sprintf("Deployment failed: %v", err),
				Timestamp:    time.Now().Unix(),
				IsError:      true,
			})
		}

	case *goployv1.MasterTask_Exec:
		execReq := t.Exec
		if d.dockerCli == nil {
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ExecResult{
					ExecResult: &goployv1.ExecCommandResponse{
						ExitCode: 1,
						Error:    "docker client not available",
					},
				},
			})
			return
		}

		exitCode, err := d.dockerCli.ExecStream(ctx, execReq.GetContainerId(), execReq.GetCommand(), func(chunk string) {
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ExecResult{
					ExecResult: &goployv1.ExecCommandResponse{
						ExitCode: -1,
						Output:   chunk,
					},
				},
			})
		})

		_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
			TaskId: taskID,
			NodeId: nodeID,
			Result: &goployv1.AgentTaskResult_ExecResult{
				ExecResult: &goployv1.ExecCommandResponse{
					ExitCode: int32(exitCode),
					Error:    errString(err),
				},
			},
		})

	case *goployv1.MasterTask_ContainerAction:
		actionReq := t.ContainerAction
		containerID, action := actionReq.GetContainerId(), actionReq.GetAction()

		if action == "reboot-node" || (containerID == "host" && (action == "reboot" || action == "reboot-node")) {
			log.Printf("[goploy-agent] received host reboot command for node %s", nodeID)
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{
						Success: true,
						Message: "host reboot scheduled",
					},
				},
			})

			go func() {
				time.Sleep(1 * time.Second)
				d.executeHostReboot()
			}()
			return
		}

		if action == "uninstall-node" {
			ok, msg := d.scheduleUninstall(containerID == "purge")
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{Success: ok, Message: msg},
				},
			})
			return
		}

		if action == "ota-preflight" {
			ok, msg := d.otaPreflight(ctx, containerID)
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{Success: ok, Message: msg},
				},
			})
			return
		}

		if action == "ota-status" {
			msg, _ := os.ReadFile(d.otaStatusPath())
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{Success: true, Message: strings.TrimSpace(string(msg))},
				},
			})
			return
		}

		if action == "ota-update" {
			ok, msg := d.scheduleOTAUpdate(containerID)
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{Success: ok, Message: msg},
				},
			})
			return
		}

		if action == PruneActionPrefix || strings.HasPrefix(action, PruneActionPrefix+":") {
			ok, msg := d.runPrune(ctx, action)
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{Success: ok, Message: msg},
				},
			})
			return
		}

		if action == "traefik-version" {
			cur, pinned, verErr := d.dockerCli.TraefikVersions(context.Background())
			raw, _ := json.Marshal(map[string]string{"current": cur, "pinned": pinned})
			msg := string(raw)
			if verErr != nil {
				msg = verErr.Error()
			}
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{Success: verErr == nil, Message: msg},
				},
			})
			return
		}

		if action == "update-traefik" {
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{
						Success: true,
						Message: "traefik update scheduled",
					},
				},
			})

			go func() {
				time.Sleep(1 * time.Second)
				d.executeTraefikUpdate()
			}()
			return
		}

		if action == "cancel-deploy" {
			cancelled := d.cancelActiveDeploy(containerID)
			msg := "deployment cancellation signalled"
			if !cancelled {
				msg = "deployment not active on node"
			}
			log.Printf("[goploy-agent] cancel-deploy for %s: %s", containerID, msg)
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{
						Success: true,
						Message: msg,
					},
				},
			})
			return
		}

		if strings.HasPrefix(action, docker.VolumeBackupActionPrefix) {
			var payload docker.VolumeBackupPayload
			rawPayload := strings.TrimPrefix(action, docker.VolumeBackupActionPrefix)
			var actResp *goployv1.ContainerActionResponse
			if err := json.Unmarshal([]byte(rawPayload), &payload); err != nil {
				actResp = &goployv1.ContainerActionResponse{Success: false, Message: "invalid volume backup payload: " + err.Error()}
			} else if res, err := docker.ExecuteVolumeBackup(ctx, d.dockerCli, payload); err != nil {
				actResp = &goployv1.ContainerActionResponse{Success: false, Message: err.Error()}
			} else {
				resBytes, _ := json.Marshal(res)
				actResp = &goployv1.ContainerActionResponse{Success: true, Message: string(resBytes)}
			}
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: actResp,
				},
			})
			return
		}

		if strings.HasPrefix(action, docker.VolumeRestoreActionPrefix) {
			var payload docker.VolumeRestorePayload
			rawPayload := strings.TrimPrefix(action, docker.VolumeRestoreActionPrefix)
			var actResp *goployv1.ContainerActionResponse
			if err := json.Unmarshal([]byte(rawPayload), &payload); err != nil {
				actResp = &goployv1.ContainerActionResponse{Success: false, Message: "invalid volume restore payload: " + err.Error()}
			} else if err := docker.ExecuteVolumeRestore(ctx, d.dockerCli, payload); err != nil {
				actResp = &goployv1.ContainerActionResponse{Success: false, Message: err.Error()}
			} else {
				actResp = &goployv1.ContainerActionResponse{Success: true, Message: "volume restored successfully"}
			}
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: actResp,
				},
			})
			return
		}

		if strings.HasPrefix(action, SyncPlaceholdersActionPrefix) {
			var syncErr error
			if os.Getenv("GOPLOY_INGRESS") != "disabled" {
				syncErr = applyPlaceholderSync(d.placeholder, traefikDynamicDir(), placeholderBackendURL(), action)
			}
			msg := "placeholder routes synchronized"
			if syncErr != nil {
				msg = syncErr.Error()
			}
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{Success: syncErr == nil, Message: msg},
				},
			})
			return
		}

		if strings.HasPrefix(action, SyncRoutesActionPrefix) {
			dynamicDir := os.Getenv("GOPLOY_TRAEFIK_DYNAMIC_DIR")
			if dynamicDir == "" {
				dynamicDir = "/etc/goploy/traefik/dynamic"
			}
			syncErr := ApplyRouteSyncAction(ctx, d.dockerCli, dynamicDir, containerID, action)
			msg := "traefik routes synchronized"
			if syncErr != nil {
				msg = syncErr.Error()
			}
			_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
				TaskId: taskID,
				NodeId: nodeID,
				Result: &goployv1.AgentTaskResult_ContainerActionResult{
					ContainerActionResult: &goployv1.ContainerActionResponse{
						Success: syncErr == nil,
						Message: msg,
					},
				},
			})
			return
		}

		var err error
		if handled, cErr := deploy.ExecuteComposeAction(ctx, containerID, action); handled {
			err = cErr
			if action == "remove" || action == "delete" {
				dynamicDir := os.Getenv("GOPLOY_TRAEFIK_DYNAMIC_DIR")
				if dynamicDir == "" {
					dynamicDir = "/etc/goploy/traefik/dynamic"
				}
				_ = traefik.RemoveDynamicConfig(dynamicDir, strings.TrimPrefix(containerID, "goploy-app-"))
			}
		} else if d.dockerCli != nil {
			err = d.dockerCli.ContainerAction(ctx, containerID, action)
			if action == "remove" || action == "delete" {
				dynamicDir := os.Getenv("GOPLOY_TRAEFIK_DYNAMIC_DIR")
				if dynamicDir == "" {
					dynamicDir = "/etc/goploy/traefik/dynamic"
				}
				_ = traefik.RemoveDynamicConfig(dynamicDir, strings.TrimPrefix(containerID, "goploy-app-"))
			}
		} else {
			err = fmt.Errorf("docker client not available")
		}
		msg := "action executed successfully"
		if err != nil {
			msg = err.Error()
		}
		_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
			TaskId: taskID,
			NodeId: nodeID,
			Result: &goployv1.AgentTaskResult_ContainerActionResult{
				ContainerActionResult: &goployv1.ContainerActionResponse{
					Success: err == nil,
					Message: msg,
				},
			},
		})

	case *goployv1.MasterTask_ContainerLogs:
		logsReq := t.ContainerLogs
		logs, err := "", fmt.Errorf("docker client not available")
		if d.dockerCli != nil {
			logs, err = d.dockerCli.Logs(ctx, logsReq.GetContainerId(), int(logsReq.GetTailLines()))
		}
		_ = d.sendTaskResult(stream, &goployv1.AgentTaskResult{
			TaskId: taskID,
			NodeId: nodeID,
			Result: &goployv1.AgentTaskResult_ContainerLogsResult{
				ContainerLogsResult: &goployv1.ContainerLogsResponse{
					Logs:  logs,
					Error: errString(err),
				},
			},
		})
	}
}

// executeHostReboot schedules an orderly reboot of the host machine by trying
// privileged docker helper containers, sysrq triggers, and systemctl fallbacks.
func (d *Daemon) executeHostReboot() {
	log.Printf("[goploy-agent] executing host reboot sequence...")

	// 1. Docker client privileged reboot helper container
	if d.dockerCli != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := d.dockerCli.RebootHost(ctx); err == nil {
			log.Printf("[goploy-agent] host reboot helper container launched successfully via Docker socket")
			return
		} else {
			log.Printf("[goploy-agent] docker reboot helper container error: %v", err)
		}
	}

	// 2. Direct docker CLI fallback if installed
	if _, err := exec.LookPath("docker"); err == nil {
		log.Printf("[goploy-agent] attempting host reboot via docker CLI fallback...")
		rebootCmd := `sync; (echo 1 > /host-proc/sys/kernel/sysrq 2>/dev/null || true); (echo b > /host-proc/sysrq-trigger 2>/dev/null || true); (chroot /host systemctl reboot 2>/dev/null || true); (chroot /host shutdown -r now 2>/dev/null || true); (chroot /host reboot 2>/dev/null || true); nsenter -t 1 -m -u -i -n -p reboot`
		_ = exec.Command("docker", "run", "--rm", "--privileged", "--pid=host", "-v", "/:/host", "-v", "/proc:/host-proc", "alpine:latest", "sh", "-c", rebootCmd).Run()
	}

	// 3. Host direct proc sysrq (if /host-sysrq-trigger or /proc/sysrq-trigger writable)
	if err := os.WriteFile("/host-sysrq-trigger", []byte("b"), 0644); err == nil {
		return
	}
	_ = os.WriteFile("/proc/sysrq-trigger", []byte("s"), 0644)
	_ = os.WriteFile("/proc/sysrq-trigger", []byte("b"), 0644)

	// 4. Host direct commands (for non-containerized standalone agent)
	if err := exec.Command("systemctl", "reboot").Run(); err == nil {
		return
	}
	if err := exec.Command("shutdown", "-r", "now").Run(); err == nil {
		return
	}
	if err := exec.Command("reboot").Run(); err == nil {
		return
	}
}

// otaStatusPath is where the node's updater leaves its verdict; the host path is /opt/goploy/data/agent.
func (d *Daemon) otaStatusPath() string {
	return filepath.Join(filepath.Dir(d.cfg.StateFile), "ota-status.json")
}

// otaPreflight says whether this node can take an update, and why not when it cannot.
func (d *Daemon) otaPreflight(ctx context.Context, channel string) (bool, string) {
	if d.dockerCli == nil {
		return false, "docker is not available to the agent"
	}
	ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	reason, err := d.dockerCli.OTAPreflight(ctx, channel)
	if err != nil {
		return false, "could not run the check: " + err.Error()
	}
	return reason == "", reason
}

// scheduleOTAUpdate launches the node's updater for commit. The updater builds with everything
// still running, so starting it before the result is sent is safe and lets a failure to start be
// reported. The master updates the control plane too; any other node only its agent.
func (d *Daemon) scheduleOTAUpdate(commit string) (bool, string) {
	if d.dockerCli == nil {
		return false, "docker is not available on this node"
	}
	_ = os.Remove(d.otaStatusPath()) // a verdict left by an earlier run must not pass for this one
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := d.dockerCli.OTAUpdate(ctx, commit, d.cfg.Role == "leader"); err != nil {
		log.Printf("[goploy-agent] ota update to %s did not start: %v", commit, err)
		return false, err.Error()
	}
	return true, "update started"
}

// scheduleUninstall starts the host uninstall after the result has been sent. The master's own agent
// never uninstalls itself from the console: that would take the control plane down.
func (d *Daemon) scheduleUninstall(purge bool) (bool, string) {
	if d.cfg.Role == "leader" {
		return false, "refusing to uninstall the master node from the console; run the uninstaller on the master host"
	}
	if d.dockerCli == nil {
		return false, "docker is not available on this node"
	}
	go func() {
		time.Sleep(1 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := d.dockerCli.UninstallNode(ctx, purge); err != nil {
			log.Printf("[goploy-agent] uninstall helper failed to start: %v", err)
		}
	}()
	return true, "uninstall scheduled"
}

// executeTraefikUpdate initiates update of the Traefik ingress container.
func (d *Daemon) executeTraefikUpdate() {
	log.Printf("[goploy-agent] executing Traefik ingress update sequence...")

	if d.dockerCli != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := d.dockerCli.UpdateTraefik(ctx); err == nil {
			log.Printf("[goploy-agent] traefik updater container launched successfully")
			return
		} else {
			log.Printf("[goploy-agent] warning: docker UpdateTraefik helper error: %v", err)
		}
	}
}

// startPeriodicPruner periodically cleans up dangling Docker images to reclaim disk space.
func (d *Daemon) startPeriodicPruner(ctx context.Context) {
	pruneInterval := 12 * time.Hour
	if intervalStr := os.Getenv("GOPLOY_DOCKER_PRUNE_INTERVAL"); intervalStr != "" {
		if parsed, err := time.ParseDuration(intervalStr); err == nil && parsed > 0 {
			pruneInterval = parsed
		}
	}

	ticker := time.NewTicker(pruneInterval)
	defer ticker.Stop()

	log.Printf("[goploy-agent] starting periodic Docker prune worker (interval: %v)", pruneInterval)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.PruneDanglingImages(ctx)
		}
	}
}

// PruneDanglingImages cleans up dangling docker images.
func (d *Daemon) PruneDanglingImages(ctx context.Context) {
	if d.dockerCli == nil {
		return
	}
	pruneFilters := filters.NewArgs()
	pruneFilters.Add("dangling", "true")
	report, err := d.dockerCli.RawClient().ImagesPrune(ctx, pruneFilters)
	if err != nil {
		log.Printf("[goploy-agent] docker images prune failed: %v", err)
		return
	}
	if report.SpaceReclaimed > 0 || len(report.ImagesDeleted) > 0 {
		log.Printf("[goploy-agent] docker images prune completed: reclaimed %d bytes (%d images removed)",
			report.SpaceReclaimed, len(report.ImagesDeleted))
	}
}

// SyncRoutesActionPrefix identifies a ContainerAction payload that updates Traefik dynamic
// routing in place without restarting containers or triggering a full redeploy.
const SyncRoutesActionPrefix = "sync-routes:"

type routeSyncPayload struct {
	ServiceName     string   `json:"serviceName"`
	Domains         []string `json:"domains"`
	TargetPort      int      `json:"targetPort"`
	EnableTLS       bool     `json:"enableTls"`
	MaintenanceMode bool     `json:"maintenanceMode,omitempty"`
	HealthCheckPath string   `json:"healthCheckPath,omitempty"`
	// Routes is set for Compose services and replaces Domains/TargetPort.
	Routes []traefik.ComposeRoute `json:"routes,omitempty"`
	// PathRoutes are domains restricted to a path prefix, kept out of Domains.
	PathRoutes []traefik.PathRoute `json:"pathRoutes,omitempty"`
	// MeshRouting and RemoteServers are set for a service on several nodes.
	MeshRouting   bool     `json:"meshRouting,omitempty"`
	RemoteServers []string `json:"remoteServers,omitempty"`
	// ConfigName, MeshService and GatewayOnly are set for the routes the master writes as the
	// gateway of a service that runs on other nodes.
	ConfigName  string `json:"configName,omitempty"`
	MeshService string `json:"meshService,omitempty"`
	GatewayOnly bool   `json:"gatewayOnly,omitempty"`
}

// ApplyRouteSyncAction decodes a sync-routes action payload and writes or removes the
// service's Traefik dynamic YAML config directly on disk.
func ApplyRouteSyncAction(ctx context.Context, dockerCli *docker.Client, dynamicDir, containerID, action string) error {
	raw := strings.TrimPrefix(action, SyncRoutesActionPrefix)
	var payload routeSyncPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return fmt.Errorf("invalid sync-routes payload: %w", err)
	}
	serviceName := strings.TrimSpace(payload.ServiceName)
	if serviceName == "" {
		serviceName = strings.TrimPrefix(strings.TrimPrefix(containerID, "/"), "goploy-app-")
	}
	if serviceName == "" {
		return fmt.Errorf("sync-routes requires a serviceName")
	}

	configName := serviceName
	if c := strings.TrimSpace(payload.ConfigName); c != "" {
		configName = c
	}
	if len(payload.Domains) == 0 && len(payload.Routes) == 0 && len(payload.PathRoutes) == 0 {
		return traefik.RemoveDynamicConfig(dynamicDir, configName)
	}

	targetPort := payload.TargetPort
	if targetPort <= 0 {
		targetPort = 80
	}

	containerHost := "goploy-app-" + serviceName
	var containerHosts []string
	if dockerCli != nil {
		allResolved := dockerCli.ResolveAllContainers(ctx, containerHost)
		if len(allResolved) > 0 {
			containerHost = allResolved[0]
			// Preserve all sibling replicas belonging to the active deployment revision
			if idx := strings.LastIndex(containerHost, "-r"); idx > 0 {
				revPrefix := containerHost[:idx+2]
				for _, h := range allResolved {
					if strings.HasPrefix(h, revPrefix) {
						containerHosts = append(containerHosts, h)
					}
				}
			}
			if len(containerHosts) == 0 {
				containerHosts = []string{containerHost}
			}
		}
	}

	if len(payload.Routes) > 0 {
		project := deploy.ComposeProjectName(serviceName)
		resolve := func(service string) []string {
			if service == "" {
				return containerHosts
			}
			if dockerCli == nil {
				return nil
			}
			return dockerCli.ResolveComposeService(ctx, project, service)
		}
		return traefik.WriteComposeRoutes(dynamicDir, serviceName, containerHost, payload.Routes, payload.MaintenanceMode, resolve)
	}

	cfg := traefik.RouteConfig{
		ServiceName:     serviceName,
		ConfigName:      configName,
		ContainerName:   containerHost,
		ContainerNames:  containerHosts,
		Domains:         payload.Domains,
		PathRoutes:      payload.PathRoutes,
		TargetPort:      targetPort,
		EnableTLS:       payload.EnableTLS,
		Network:         "goploy-network",
		HealthCheckPath: payload.HealthCheckPath,
		MaintenanceMode: payload.MaintenanceMode,
		MeshRouting:     payload.MeshRouting,
		RemoteServers:   payload.RemoteServers,
		MeshService:     payload.MeshService,
		GatewayOnly:     payload.GatewayOnly,
	}
	return traefik.WriteDynamicConfig(dynamicDir, cfg)
}
