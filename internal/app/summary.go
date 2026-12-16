package app

import (
	"fmt"
	"math"
	"strings"
)

type fleetCount struct {
	total    float64
	reported bool
	partial  bool
}

func (c fleetCount) display() string {
	if !c.reported {
		return "-"
	}
	if c.partial {
		return fmt.Sprintf("%.0f*", c.total)
	}
	return fmt.Sprintf("%.0f", c.total)
}

// rankCountSample records disagreement across reports for the same worker rank.
// A conflicting value is omitted instead of treating a duplicated rank as extra work.
type rankCountSample struct {
	value    float64
	reported bool
	conflict bool
}

func (s *rankCountSample) observe(row Obj, field string) {
	value, ok := row[field].(float64)
	if !ok || value < 0 || math.IsInf(value, 0) || math.IsNaN(value) || math.Trunc(value) != value {
		return
	}
	if s.reported && s.value != value {
		s.conflict = true
	}
	s.value, s.reported = value, true
}

type fleetRank struct {
	worker string
	rank   float64
}

type rankPressure struct {
	running, queued rankCountSample
}

func fleetPressure(s Snapshot) (running, queued fleetCount, disagreement bool) {
	if s.LoadErr != nil || s.At.IsZero() {
		return
	}
	ranks := make(map[fleetRank]rankPressure)
	workersWithReports := make(map[string]bool)
	incomplete := false
	for _, row := range loadRows(s.Loads) {
		worker := str(row, "worker")
		rank, ok := row["dp_rank"].(float64)
		if worker == "" || !ok || rank < 0 || math.IsInf(rank, 0) || math.IsNaN(rank) || math.Trunc(rank) != rank {
			incomplete = true
			continue
		}
		key := fleetRank{worker, rank}
		sample := ranks[key]
		sample.running.observe(row, "num_running_reqs")
		sample.queued.observe(row, "num_waiting_reqs")
		ranks[key] = sample
		workersWithReports[worker] = true
	}
	if s.Err != nil {
		incomplete = true
	} else {
		for _, worker := range s.Workers {
			if workerHasReadyMember(worker) && !workersWithReports[str(worker, "url")] {
				incomplete = true
			}
		}
	}
	for _, sample := range ranks {
		running = sumRankCount(running, sample.running)
		queued = sumRankCount(queued, sample.queued)
		disagreement = disagreement || sample.running.conflict || sample.queued.conflict
	}
	running.partial = running.partial || incomplete
	queued.partial = queued.partial || incomplete
	return
}

func sumRankCount(total fleetCount, sample rankCountSample) fleetCount {
	if !sample.reported || sample.conflict {
		total.partial = true
		return total
	}
	total.reported = true
	total.total += sample.value
	return total
}

func workerHasReadyMember(worker Obj) bool {
	if members, ok := worker["members"].(map[string]Obj); ok {
		for _, member := range members {
			if workerReadiness(member) == "ready" {
				return true
			}
		}
		return false
	}
	return workerReadiness(worker) == "ready"
}

func workerReadiness(worker Obj) string {
	switch strings.ToLower(status(worker)) {
	case "paused":
		return "paused"
	case "failed", "not_ready", "unhealthy":
		return "unhealthy"
	case "ready":
		if healthy, reported := worker["is_healthy"].(bool); reported && !healthy {
			return "unhealthy"
		}
		return "ready"
	default:
		return "other"
	}
}

func fleetWorkerReadiness(worker Obj) string {
	members, ok := worker["members"].(map[string]Obj)
	if !ok {
		return workerReadiness(worker)
	}
	if status(worker) == "diverged" || str(worker, "worker_type") == "mixed" {
		return "diverged"
	}
	claimed := ""
	for _, member := range members {
		if member == nil {
			return "diverged"
		}
		readiness := workerReadiness(member)
		if claimed != "" && claimed != readiness {
			return "diverged"
		}
		claimed = readiness
	}
	return claimed
}

// fleetSummary uses the complete snapshot, independent of dashboard filters.
func fleetSummary(s Snapshot) (health, pressure, note string) {
	ready, paused, unhealthy := "-", "-", "-"
	var notes []string
	if s.Err != nil {
		notes = append(notes, "workers stale")
	} else if !s.At.IsZero() {
		counts := make(map[string]int)
		for _, worker := range s.Workers {
			counts[fleetWorkerReadiness(worker)]++
		}
		ready = fmt.Sprint(counts["ready"])
		paused = fmt.Sprint(counts["paused"])
		unhealthy = fmt.Sprint(counts["unhealthy"])
		if n := counts["diverged"]; n > 0 {
			notes = append(notes, fmt.Sprintf("diverged %d", n))
		}
	}
	running, queued, disagreement := fleetPressure(s)
	if s.LoadErr != nil {
		notes = append(notes, "loads stale")
	}
	if disagreement {
		notes = append(notes, "ranks disagree")
	}
	if running.reported && running.partial || queued.reported && queued.partial {
		notes = append(notes, "* partial load")
	}
	return fmt.Sprintf("Ready %s  Paused %s  Unhealthy %s", ready, paused, unhealthy),
		fmt.Sprintf("Running %s  Queued %s", running.display(), queued.display()),
		strings.Join(notes, " | ")
}
