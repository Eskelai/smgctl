package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Eskelai/smgctl/internal/statefile"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

func (m Manager) invPath(address string) string {
	return filepath.Join(m.Dir, "inventory", fmt.Sprintf("%x.json", sha256.Sum256([]byte(address))))
}

type Inventory struct {
	Spec     Obj    `json:"spec"`
	WorkerID string `json:"worker_id"`
	Visible  string `json:"visible_fingerprint"`
}

func visibleFingerprint(w Obj) string {
	v := Obj{}
	for k, a := range w {
		switch k {
		case "id", "status", "is_healthy", "load", "engine_load", "job_status", "stalled", "local_phase", "http2", "updated_at", "created_at":
			continue
		}
		v[k] = a
	}
	b, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (m Manager) loadInventory(w Obj) (Obj, error) {
	b, e := os.ReadFile(m.invPath(str(w, "url")))
	if os.IsNotExist(e) {
		return nil, errors.New("no authoritative spec; use inventory import -f FILE or cordon --spec FILE")
	}
	if e != nil {
		return nil, e
	}
	var i Inventory
	if e = json.Unmarshal(b, &i); e != nil {
		return nil, e
	}
	if i.Spec == nil || i.WorkerID != str(w, "id") || i.Visible != visibleFingerprint(w) {
		return nil, errors.New("worker identity or visible configuration changed; re-import authoritative spec")
	}
	return i.Spec, nil
}
func (m Manager) saveInventory(spec, live Obj) error {
	if str(live, "id") == "" || str(live, "url") != str(spec, "url") {
		return errors.New("cannot bind inventory to live worker")
	}
	if e := checkSpecMatches(spec, live); e != nil {
		return e
	}
	return statefile.WriteJSON(m.invPath(str(spec, "url")), Inventory{spec, str(live, "id"), visibleFingerprint(live)})
}
func validateSpec(spec Obj) error {
	if isPD(spec) {
		return pdError
	}
	u, e := url.Parse(str(spec, "url"))
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "grpc" && u.Scheme != "grpcs") {
		return errors.New("unsupported or credential-bearing worker URL")
	}
	if hasSecret(spec) {
		return errors.New("credential-bearing spec unsupported; no secrets are stored in inventory")
	}
	return nil
}
func hasSecret(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, a := range x {
			l := strings.ToLower(k)
			if strings.Contains(l, "api_key") || strings.Contains(l, "password") || strings.Contains(l, "secret") || strings.Contains(l, "authorization") || strings.Contains(l, "token_env") || l == "token" {
				if a != nil && !(func() bool { s, ok := a.(string); return ok && s == "" })() {
					return true
				}
			}
			if hasSecret(a) {
				return true
			}
		}
	case []any:
		for _, a := range x {
			if hasSecret(a) {
				return true
			}
		}
	}
	return false
}
func unsupported(w Obj) bool {
	if isPD(w) || rankCount(w) > 1 {
		return true
	}
	if t := str(w, "worker_type"); t != "" && t != "regular" {
		return true
	}
	if str(w, "runtime_type") == "external" {
		return true
	}
	if str(w, "connection_mode") == "zmq" {
		return true
	}
	if n, ok := w["dp_size"].(float64); ok && n > 1 {
		return true
	}
	if w["dp_rank"] != nil || str(w, "dp_base_url") != "" || str(w, "pd_pairing") != "" {
		return true
	}
	if labels, ok := w["labels"].(map[string]any); ok {
		for k := range labels {
			if strings.HasPrefix(k, "smg.ai/discovery-") {
				return true
			}
		}
	}
	return false
}

// Check the explicitly supplied fields that the gateway actually reports. Cannot verify hidden credentials or omitted defaults.
func checkSpecMatches(spec, live Obj) error {
	for _, k := range []string{"priority", "cost", "worker_type", "connection_mode", "runtime_type", "health", "overload", "http_pool", "resilience", "labels"} {
		if a, ok := spec[k]; ok && live[k] != nil && !subset(a, live[k]) {
			return fmt.Errorf("authoritative spec differs from live worker field %s; refresh inventory", k)
		}
	}
	return nil
}
func subset(a, b any) bool {
	if x, ok := a.(map[string]any); ok {
		y, ok := b.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range x {
			if !subset(v, y[k]) {
				return false
			}
		}
		return true
	}
	aa, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return reflect.DeepEqual(aa, bb)
}
func (m Manager) finishResume(r Record, live Obj) error {
	if e := m.saveInventory(r.Spec, live); e != nil {
		return e
	}
	return statefile.Remove(m.path(r.ID))
}
func (m Manager) journalFor(key string) (Record, error) {
	rs, e := m.records()
	if e != nil {
		return Record{}, e
	}
	var found []Record
	for _, r := range rs {
		if key == r.ID || key == r.NewID || matchesWorker(r.Spec, key) {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		return Record{}, errors.New("expected exactly one matching pause journal")
	}
	return found[0], nil
}
func (m Manager) ensureNoJournal(address string) error {
	rs, e := m.records()
	if e != nil {
		return e
	}
	for _, r := range rs {
		if str(r.Spec, "url") == address {
			return errors.New("unfinished or paused worker; reconcile/uncordon first")
		}
	}
	return nil
}

// Reconcile never sends a mutation to SMG. Ambiguous submissions require explicit operator verification.
func (m Manager) reconcile(ctx context.Context, key string, confirmAbsent, confirmPresent bool) error {
	unlock, e := m.lock()
	if e != nil {
		return e
	}
	defer unlock()
	r, e := m.journalFor(key)
	if e != nil {
		return e
	}
	ws, e := m.C.list(ctx, "")
	if e != nil {
		return e
	}
	var found []Obj
	for _, w := range ws {
		if str(w, "url") == str(r.Spec, "url") {
			found = append(found, w)
		}
	}
	if len(found) > 1 {
		return errors.New("multiple matching URLs; inspect gateway")
	}
	if len(found) == 0 {
		if r.Phase == "Cordoning" || r.Phase == "Paused" {
			_, e = m.C.get(ctx, r.ID)
			if missing(e) {
				r.Phase = "Paused"
				return m.save(r)
			}
			if e != nil {
				return e
			}
			return errors.New("old ID still exists; wait or inspect")
		}
		if r.Phase == "Resuming" {
			if r.NewID != "" {
				_, e = m.C.get(ctx, r.NewID)
				if !missing(e) {
					if e != nil {
						return e
					}
					return errors.New("resume job still exists; wait")
				}
			}
			if !confirmAbsent {
				return errors.New("registration may still be pending; inspect SMG logs, then reconcile --confirm-absent")
			}
			r.Phase = "Paused"
			r.NewID = ""
			return m.save(r)
		}
	}
	if len(found) == 1 {
		w := found[0]
		id := str(w, "id")
		live, e := m.C.get(ctx, id)
		if e != nil {
			return e
		}
		job, _ := live["job_status"].(map[string]any)
		if str(live, "status") != "ready" || (job != nil && (str(job, "status") != "failed" || !confirmPresent)) {
			return errors.New("worker not ready or job present; inspect gateway")
		}
		if isPD(live) {
			return pdError
		}
		if e = checkSpecMatches(r.Spec, live); e != nil {
			return e
		}
		if r.Phase == "Resuming" && r.NewID == id && id != "" {
			return m.finishResume(r, live)
		}
		if !confirmPresent {
			return errors.New("worker present but operation identity uncertain; verify spec and ownership, then reconcile --confirm-present")
		}
		return m.finishResume(r, live)
	}
	return errors.New("unknown journal phase")
}
