package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"time"
)

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (m Manager) cordon(ctx context.Context, key string, spec Obj) error {
	return m.maintenance(ctx, "cordon", key, spec, "")
}
func (m Manager) uncordon(ctx context.Context, key string) error {
	return m.maintenance(ctx, "uncordon", key, nil, "")
}

type maintenancePlan struct {
	member meshMember
	record Record
	body   Obj
}

// Hold every local lock through preflight and execution. Remote operations
// cannot be rolled back safely if a later member fails.
func (m Manager) maintenance(ctx context.Context, action, key string, spec Obj, env string) error {
	if env != "" && !envName.MatchString(env) {
		return errors.New("invalid API key environment variable name")
	}
	members := m.C.members
	if len(members) == 0 {
		members = []meshMember{{m.C.Base, m}}
	}
	var plans []maintenancePlan
	for _, member := range members {
		manager := member.manager
		unlock, err := manager.lock()
		if err != nil {
			return fmt.Errorf("%s: %w", member.name, err)
		}
		defer unlock()
		if err := manager.guardPending(); err != nil {
			return fmt.Errorf("%s: %w", member.name, err)
		}
		plan := maintenancePlan{member: member}
		if action == "cordon" {
			plan.record, err = manager.prepareCordon(ctx, key, spec, env)
		} else {
			plan.record, plan.body, err = manager.prepareResume(ctx, key)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", member.name, err)
		}
		if len(plans) > 0 && str(plan.record.Spec, "url") != str(plans[0].record.Spec, "url") {
			return errors.New("selector resolves to different worker URLs across members; use a full URL")
		}
		plans = append(plans, plan)
	}
	for i, plan := range plans {
		member := plan.member
		if len(plans) > 1 {
			fmt.Fprintf(os.Stderr, "[%d/%d] %s: %s %s\n", i+1, len(plans), safeText(member.name), action, safeText(str(plan.record.Spec, "url")))
		}
		var err error
		if action == "cordon" {
			err = member.manager.deregister(ctx, plan.record)
		} else {
			err = member.manager.resume(ctx, plan.record, plan.body)
		}
		if err != nil {
			return fmt.Errorf("%s: %w (stopped; inspect member state before retrying)", member.name, err)
		}
		if len(plans) > 1 {
			fmt.Fprintf(os.Stderr, "%s: completed\n", safeText(member.name))
		}
	}
	return nil
}

func (m Manager) prepareResume(ctx context.Context, key string) (Record, Obj, error) {
	r, err := m.journalFor(key)
	if err != nil {
		return r, nil, err
	}
	if r.Phase != "Paused" {
		return r, nil, errors.New("unfinished journal; reconcile manually before retry")
	}
	if err := validateSpec(r.Spec); err != nil {
		return r, nil, err
	}
	if isPD(r.Spec) {
		return r, nil, pdError
	}
	if unsupported(r.Spec) {
		return r, nil, errors.New("unsupported registration in pause journal")
	}
	body := maps.Clone(r.Spec)
	if r.APIKeyEnv != "" {
		if !envName.MatchString(r.APIKeyEnv) {
			return r, nil, errors.New("invalid API key environment variable name")
		}
		value := os.Getenv(r.APIKeyEnv)
		if value == "" {
			return r, nil, fmt.Errorf("worker API key variable %s missing or empty", r.APIKeyEnv)
		}
		body["api_key"] = value
	}
	workers, err := m.C.list(ctx, "")
	if err != nil {
		return r, nil, err
	}
	for _, w := range workers {
		if str(w, "url") == str(r.Spec, "url") {
			return r, nil, errors.New("worker already registered; reconcile manually")
		}
	}
	return r, body, nil
}

// Remember only label names supplied by the engine, excluding user labels.
func engineLabelKeys(w, spec Obj) []string {
	labels, _ := w["labels"].(Obj)
	configured, _ := spec["labels"].(Obj)
	var keys []string
	for k := range labels {
		if _, ok := configured[k]; !ok {
			keys = append(keys, k)
		}
	}
	return keys
}

func metadataPresent(r Record, w Obj) bool {
	labels, _ := w["labels"].(Obj)
	for _, key := range r.EngineLabels {
		if str(labels, key) != "" {
			return true
		}
	}
	if len(r.EngineLabels) > 0 {
		return false
	}
	return len(engineLabelKeys(w, r.Spec)) > 0 || workerModels(w) != "-" && (r.APIKeyEnv == "" || workerModels(r.Spec) == "-")
}

func (m Manager) verifyResume(ctx context.Context, r Record) (Obj, error) {
	deadline := time.Now().Add(3 * time.Second)
	for {
		live, err := m.C.get(ctx, r.NewID)
		if err != nil {
			return nil, err
		}
		if str(live, "status") != "ready" || live["job_status"] != nil {
			return nil, errors.New("worker no longer ready; reconcile before retrying")
		}
		if isPD(live) {
			return nil, pdError
		}
		if metadataPresent(r, live) {
			return live, nil
		}
		if time.Now().After(deadline) {
			warning := fmt.Sprintf("WARNING: %s ready without engine metadata; check credentials and probes", safeText(str(r.Spec, "url")))
			if m.C.warn != nil {
				m.C.warn(warning)
			} else {
				fmt.Fprintln(os.Stderr, warning)
			}
			return live, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}
