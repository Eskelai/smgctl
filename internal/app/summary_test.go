package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestFleetSummary(t *testing.T) {
	ready := Obj{"url": "http://worker-a", "status": "ready"}
	paused := Obj{"url": "http://worker-b", "status": "Paused"}
	unhealthy := Obj{"url": "http://worker-c", "status": "ready", "is_healthy": false}
	workers := []Obj{ready, paused, unhealthy}
	now := time.Unix(1, 0)
	row := Obj{"worker": "http://worker-a", "dp_rank": float64(0), "num_running_reqs": float64(0), "num_waiting_reqs": float64(0)}

	for _, tc := range []struct {
		name                   string
		snapshot               Snapshot
		health, pressure, note string
	}{
		{"connecting", Snapshot{}, "Ready -  Paused -  Unhealthy -", "Running -  Queued -", ""},
		{"empty", Snapshot{At: now, Workers: []Obj{}, Loads: Obj{"loads": []any{}}}, "Ready 0  Paused 0  Unhealthy 0", "Running -  Queued -", ""},
		{"reported zero", Snapshot{At: now, Workers: workers, Loads: Obj{"loads": []any{row}}}, "Ready 1  Paused 1  Unhealthy 1", "Running 0  Queued 0", ""},
		{"stale workers", Snapshot{At: now, Workers: workers, Err: errors.New("worker list failed"), Loads: Obj{"loads": []any{row}}}, "Ready -  Paused -  Unhealthy -", "Running 0*  Queued 0*", "workers stale | * partial load"},
		{"stale loads", Snapshot{At: now, Workers: workers, Loads: Obj{"loads": []any{row}}, LoadErr: errors.New("load failed")}, "Ready 1  Paused 1  Unhealthy 1", "Running -  Queued -", "loads stale"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			health, pressure, note := fleetSummary(tc.snapshot)
			if health != tc.health || pressure != tc.pressure || note != tc.note {
				t.Fatalf("summary = %q | %q | %q, want %q | %q | %q", health, pressure, note, tc.health, tc.pressure, tc.note)
			}
		})
	}
}

func TestFleetSummaryMesh(t *testing.T) {
	const a, b, c = "http://worker-a", "http://worker-b", "http://worker-c"
	workers := []Obj{
		{"url": a, "status": "ready", "members": map[string]Obj{"primary": {"status": "ready"}, "secondary": {"status": "ready"}}},
		{"url": b, "status": "ready", "members": map[string]Obj{"primary": {"status": "ready"}, "secondary": {"status": "ready", "is_healthy": false}}},
		{"url": c, "status": "diverged", "members": map[string]Obj{"primary": {"status": "ready"}, "secondary": nil}},
	}
	loads := []any{
		Obj{"worker": a, "member": "primary", "dp_rank": float64(0), "num_running_reqs": float64(3), "num_waiting_reqs": float64(2)},
		Obj{"worker": a, "member": "secondary", "dp_rank": float64(0), "num_running_reqs": float64(3), "num_waiting_reqs": float64(2)},
		Obj{"worker": a, "member": "primary", "dp_rank": float64(1), "num_running_reqs": float64(7), "num_waiting_reqs": float64(3)},
		Obj{"worker": a, "member": "secondary", "dp_rank": float64(1), "num_running_reqs": float64(7), "num_waiting_reqs": float64(5)},
		Obj{"worker": c, "member": "primary", "dp_rank": float64(0), "num_running_reqs": float64(4)},
	}
	s := Snapshot{At: time.Unix(1, 0), Workers: workers, Loads: Obj{"loads": loads}}
	health, pressure, note := fleetSummary(s)
	if health != "Ready 1  Paused 0  Unhealthy 0" || pressure != "Running 14*  Queued 2*" || note != "diverged 2 | ranks disagree | * partial load" {
		t.Fatalf("unexpected summary: %s | %s | %s", health, pressure, note)
	}
	u := newUI(context.Background(), Config{}, Manager{}, "mesh", Options{})
	u.Snap = s
	u.Filter = "no matching workers"
	view := u.render()
	if !strings.Contains(view, health+" | "+pressure) || !strings.Contains(view, "workers(mesh)[0]") {
		t.Fatal("dashboard summary changed with the worker filter", view)
	}
}
