package orchestrator

import (
	"testing"

	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

func ctr(name, state, health string, routed bool) *goployv1.DeploymentContainerState {
	return &goployv1.DeploymentContainerState{DeploymentId: "d", ContainerName: name, State: state, Health: health, Routed: routed}
}

func TestDecideInterrupted(t *testing.T) {
	cases := []struct {
		name     string
		cs       []*goployv1.DeploymentContainerState
		replicas int
		route    bool
		want     interruptedOutcome
	}{
		{"no containers", nil, 1, true, outcomeFailed},
		{"healthy and routed", []*goployv1.DeploymentContainerState{ctr("a", "running", "healthy", true)}, 1, true, outcomeLive},
		{"no health check, routed", []*goployv1.DeploymentContainerState{ctr("a", "running", "", true)}, 1, true, outcomeLive},
		{"healthy but traffic never switched", []*goployv1.DeploymentContainerState{ctr("a", "running", "healthy", false)}, 1, true, outcomeFailed},
		{"database needs no route", []*goployv1.DeploymentContainerState{ctr("a", "running", "healthy", false)}, 1, false, outcomeLive},
		{"exited", []*goployv1.DeploymentContainerState{ctr("a", "exited", "", true)}, 1, true, outcomeFailed},
		{"unhealthy", []*goployv1.DeploymentContainerState{ctr("a", "running", "unhealthy", true)}, 1, true, outcomeFailed},
		{"still starting", []*goployv1.DeploymentContainerState{ctr("a", "running", "starting", true)}, 1, true, outcomePending},
		{"missing replica", []*goployv1.DeploymentContainerState{ctr("a", "running", "healthy", true)}, 2, true, outcomeFailed},
		{"all replicas ok", []*goployv1.DeploymentContainerState{ctr("a", "running", "healthy", true), ctr("b", "running", "healthy", true)}, 2, true, outcomeLive},
	}
	for _, c := range cases {
		got, reason := decideInterrupted(c.cs, c.replicas, c.route)
		if got != c.want {
			t.Errorf("%s: got %v (%s), want %v", c.name, got, reason, c.want)
		}
	}
}

func TestReconcilerNeedsConsecutiveMisses(t *testing.T) {
	var r deployReconciler
	none := map[string]bool{}
	for i := 1; i < reconcileMissThreshold; i++ {
		if due := r.observe("n1", []string{"d1"}, none); len(due) != 0 {
			t.Fatalf("heartbeat %d: not due yet, got %v", i, due)
		}
	}
	// The agent lists it as active again: the count starts over.
	if due := r.observe("n1", []string{"d1"}, map[string]bool{"d1": true}); len(due) != 0 {
		t.Fatalf("active deployment must never be due, got %v", due)
	}
	for i := 1; i < reconcileMissThreshold; i++ {
		if due := r.observe("n1", []string{"d1"}, none); len(due) != 0 {
			t.Fatalf("count must restart after an active heartbeat, got %v", due)
		}
	}
	if due := r.observe("n1", []string{"d1"}, none); len(due) != 1 || due[0] != "d1" {
		t.Fatalf("expected d1 due after %d consecutive misses, got %v", reconcileMissThreshold, due)
	}
	// Another node's heartbeat does not advance this one.
	if due := r.observe("n2", []string{"d1"}, none); len(due) != 0 {
		t.Fatalf("counts are per node, got %v", due)
	}
}
