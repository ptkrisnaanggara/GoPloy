package orchestrator

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ptkrisnaanggara/goploy/internal/events"
	"github.com/ptkrisnaanggara/goploy/internal/store/db"
	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

// reconcileMissThreshold is how many consecutive heartbeats must omit a deployment from the
// agent's active list before it counts as interrupted. At the 3s heartbeat this is about 9s,
// far longer than the gap between dispatching a deployment and the agent registering it.
const reconcileMissThreshold = 3

// deployReconciler counts, per node, the heartbeats that missed each in-flight deployment.
type deployReconciler struct {
	mu     sync.Mutex
	misses map[string]map[string]int // nodeID -> deploymentID -> consecutive misses

	fanouts  map[string]*deployFanout          // deploymentID -> its running pipeline
	outcomes map[string]map[string]nodeOutcome // deploymentID -> nodeID, for deployments without a pipeline
}

// deployFanout is how a running pipeline hears that a node's agent dropped its deployment.
type deployFanout struct {
	nodes  int
	waits  func(nodeID string) bool // the node takes part and has not finished
	report func(nodeID string, live bool, reason string)
}

type nodeOutcome struct {
	live   bool
	reason string
}

func (r *deployReconciler) setFanout(depID string, f *deployFanout) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fanouts == nil {
		r.fanouts = make(map[string]*deployFanout)
	}
	r.fanouts[depID] = f
}

func (r *deployReconciler) dropFanout(depID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.fanouts, depID)
}

func (r *deployReconciler) fanout(depID string) *deployFanout {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.fanouts[depID]
}

// addOutcome stores what became of depID on nodeID and returns a copy of all outcomes so far.
func (r *deployReconciler) addOutcome(depID, nodeID string, out nodeOutcome) map[string]nodeOutcome {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.outcomes == nil {
		r.outcomes = make(map[string]map[string]nodeOutcome)
	}
	if r.outcomes[depID] == nil {
		r.outcomes[depID] = make(map[string]nodeOutcome)
	}
	r.outcomes[depID][nodeID] = out
	return maps.Clone(r.outcomes[depID])
}

func (r *deployReconciler) dropOutcomes(depID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.outcomes, depID)
}

// observe records one heartbeat for nodeID and returns the candidates that have now been missed
// reconcileMissThreshold times in a row. Deployments that are active, or no longer candidates,
// drop out of the count.
func (r *deployReconciler) observe(nodeID string, candidates []string, active map[string]bool) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.misses == nil {
		r.misses = make(map[string]map[string]int)
	}
	prev := r.misses[nodeID]
	next := make(map[string]int, len(candidates))
	var due []string
	for _, id := range candidates {
		if active[id] {
			continue
		}
		next[id] = prev[id] + 1
		if next[id] >= reconcileMissThreshold {
			due = append(due, id)
		}
	}
	r.misses[nodeID] = next
	return due
}

func (r *deployReconciler) forget(nodeID, depID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.misses[nodeID], depID)
}

type interruptedOutcome int

const (
	outcomePending interruptedOutcome = iota
	outcomeLive
	outcomeFailed
)

// decideInterrupted decides what an in-flight deployment turned into, from the containers the
// agent reports for it. It is only called once the agent no longer has an executor for it.
// routeRequired is false for services that serve no HTTP route (databases).
func decideInterrupted(containers []*goployv1.DeploymentContainerState, wantReplicas int, routeRequired bool) (interruptedOutcome, string) {
	if len(containers) == 0 {
		return outcomeFailed, "no container was created for this deployment"
	}
	starting := false
	for _, c := range containers {
		if c.GetState() != "running" {
			return outcomeFailed, fmt.Sprintf("container %s is %s", c.GetContainerName(), c.GetState())
		}
		switch c.GetHealth() {
		case "unhealthy":
			return outcomeFailed, fmt.Sprintf("container %s is unhealthy", c.GetContainerName())
		case "starting":
			starting = true
		}
	}
	if wantReplicas < 1 {
		wantReplicas = 1
	}
	if len(containers) != wantReplicas {
		return outcomeFailed, fmt.Sprintf("expected %d replicas, found %d", wantReplicas, len(containers))
	}
	if routeRequired {
		for _, c := range containers {
			if !c.GetRouted() {
				return outcomeFailed, "interrupted before traffic was switched; the previous deployment is still serving"
			}
		}
	}
	if starting {
		return outcomePending, ""
	}
	return outcomeLive, "containers are running, healthy and routed"
}

// reconcileInterruptedDeployments resolves deployments left in building/deploying on nodeID whose
// executor is gone. It acts only on agents that report deployment state, only after the agent has
// omitted the deployment from its active list for several heartbeats in a row, and never touches a
// deployment the agent still lists as active.
func (o *Orchestrator) reconcileInterruptedDeployments(ctx context.Context, nodeID string, req *goployv1.HeartbeatRequest) {
	if !req.GetReportsDeployments() {
		return
	}
	rows, err := o.db.QueryContext(ctx, `SELECT d.id FROM deployments d JOIN services s ON s.id = d.service_id
		WHERE d.status IN ('building', 'deploying') AND (s.node_id = ?
			OR EXISTS (SELECT 1 FROM service_placements p WHERE p.service_id = s.id AND p.node_id = ?))`, nodeID, nodeID)
	if err != nil {
		return
	}
	var candidates []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			candidates = append(candidates, id)
		}
	}
	_ = rows.Close()

	active := make(map[string]bool, len(req.GetActiveDeploymentIds()))
	for _, id := range req.GetActiveDeploymentIds() {
		active[id] = true
	}
	for _, depID := range o.reconciler.observe(nodeID, candidates, active) {
		if o.resolveInterrupted(ctx, nodeID, depID, req.GetDeploymentContainers()) {
			o.reconciler.forget(nodeID, depID)
		}
	}
}

// resolveInterrupted settles an interrupted deployment on one node. A deployment on several nodes
// ends only when all of them are settled. It reports whether the deployment reached a final state.
func (o *Orchestrator) resolveInterrupted(ctx context.Context, nodeID, depID string, all []*goployv1.DeploymentContainerState) bool {
	dep, err := o.queries.GetDeploymentByID(ctx, depID)
	if err != nil || (dep.Status != "building" && dep.Status != "deploying") {
		return err == nil
	}
	srv, err := o.queries.GetServiceByID(ctx, dep.ServiceID)
	if err != nil {
		return false
	}
	// Compose containers carry no deployment label, so there is nothing to check them against.
	if srv.Type == "compose" || strings.TrimSpace(srv.ComposeFile) != "" {
		return false
	}

	fan := o.reconciler.fanout(depID)
	if fan != nil && !fan.waits(nodeID) {
		return false
	}
	nodes := o.ServiceNodeIDs(ctx, srv)
	if fan == nil && !slices.Contains(nodes, nodeID) {
		return false
	}

	var mine []*goployv1.DeploymentContainerState
	for _, c := range all {
		if c.GetDeploymentId() == depID {
			mine = append(mine, c)
		}
	}
	outcome, reason := decideInterrupted(mine, int(srv.Replicas), srv.Type != "database")
	if outcome == outcomePending {
		return false
	}
	if fan != nil && fan.nodes > 1 {
		log.Printf("[orchestrator] deployment %s was interrupted on %s: %s", depID, nodeID, reason)
		fan.report(nodeID, outcome == outcomeLive, reason)
		return false
	}
	if fan == nil && len(nodes) > 1 {
		done := o.reconciler.addOutcome(depID, nodeID, nodeOutcome{live: outcome == outcomeLive, reason: reason})
		for _, id := range nodes {
			if _, ok := done[id]; !ok && o.GetAgentSession(id) != nil {
				return false
			}
		}
		for id, out := range done {
			if out.live {
				o.recordNodeRelease(ctx, srv.ID, id, depID)
			} else {
				outcome, reason = outcomeFailed, fmt.Sprintf("node %s: %s", id, out.reason)
			}
		}
	}

	now := time.Now().UTC()
	status := "failed"
	stepStatus := "failed"
	if outcome == outcomeLive {
		status, stepStatus = "live", "success"
	}
	var steps []DeploymentStepJSON
	_ = json.Unmarshal([]byte(dep.Steps), &steps)
	for i := range steps {
		if steps[i].Status == "running" {
			steps[i].Status = stepStatus
			steps[i].FinishedAt = formatStepTime(now)
		}
	}
	stepsBytes, _ := json.Marshal(steps)
	logMsg := fmt.Sprintf("[%s] [Reconcile] The agent no longer runs this deployment: %s. Marked %s.\n", now.Format("15:04:05"), reason, status)
	durationMs := now.Sub(dep.CreatedAt).Milliseconds()

	// Persist before stopping the pipeline so its 15 minute timeout can never overwrite the result.
	if err := o.queries.UpdateDeploymentStatus(ctx, db.UpdateDeploymentStatusParams{
		ID:         depID,
		Status:     status,
		DurationMs: durationMs,
		FinishedAt: sql.NullTime{Time: now, Valid: true},
		Steps:      string(stepsBytes),
		Logs:       dep.Logs + logMsg,
		Url:        dep.Url,
	}); err != nil {
		return false
	}
	o.deployQ.cancelPipeline(depID)
	o.reconciler.dropOutcomes(depID)
	if len(nodes) > 1 {
		go func() {
			if err := o.SyncServiceRoutes(context.Background(), srv.ID); err != nil {
				log.Printf("[mesh] sync routes of service %s after deploy %s: %v", srv.ID, depID, err)
			}
		}()
	}
	log.Printf("[orchestrator] reconciled interrupted deployment %s on %s: %s (%s)", depID, nodeID, status, reason)

	serviceStatus := ""
	if outcome == outcomeLive {
		serviceStatus = "healthy"
		_, _ = o.db.ExecContext(ctx, "UPDATE deployments SET status = 'superseded' WHERE service_id = ? AND id != ? AND status = 'live'", srv.ID, depID)
		if dep.CommitHash != "" {
			_, _ = o.db.ExecContext(ctx, "UPDATE services SET commit_hash = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?", dep.CommitHash, srv.ID)
			srv.CommitHash = dep.CommitHash
		}
		_, _ = o.db.ExecContext(ctx, "UPDATE deployments SET config_snapshot = ? WHERE id = ?", o.marshalDeploymentConfigSnapshot(ctx, srv), depID)
	} else {
		// A failed deployment only takes the service down if nothing else is serving it.
		var serving int
		_ = o.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM deployments WHERE service_id = ? AND id != ? AND status = 'live'", srv.ID, depID).Scan(&serving)
		if serving == 0 {
			serviceStatus = "error"
		}
	}
	if serviceStatus != "" {
		_ = o.queries.UpdateServiceStatus(ctx, db.UpdateServiceStatusParams{ID: srv.ID, Status: serviceStatus})
		o.bus.Publish(events.Event{Type: events.EventServiceUpdated, Payload: map[string]any{"service_id": srv.ID, "status": serviceStatus}})
	}
	o.bus.Publish(events.Event{Type: events.EventDeploymentLog, Payload: map[string]any{
		"deployment_id": depID, "service_id": srv.ID, "step": "Reconcile", "message": logMsg,
		"status": status, "is_error": status == "failed", "steps": steps,
	}})
	o.DispatchDeploymentNotification(ctx, DeploymentNotificationData{
		ServiceName: srv.Name, CommitHash: dep.CommitHash, Branch: dep.Branch,
		Status: status, DurationMs: durationMs, URL: dep.Url, ErrorMsg: reason,
	})
	return true
}
