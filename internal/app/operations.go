package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Eskelai/smgctl/internal/statefile"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (m Manager) importSpec(ctx context.Context, spec Obj) error {
	unlock, e := m.lock()
	if e != nil {
		return e
	}
	defer unlock()
	if e = m.guardPending(); e != nil {
		return e
	}
	if e = validateSpec(spec); e != nil {
		return e
	}
	if e = m.ensureNoJournal(str(spec, "url")); e != nil {
		return e
	}
	w, e := m.localWorker(ctx, str(spec, "url"))
	if e != nil {
		return e
	}
	if e = checkSpecMatches(spec, w); e != nil {
		return e
	}
	return m.saveInventory(spec, w)
}

// A mutation marker blocks further mutations after ambiguous create/edit/delete outcomes.
type Pending struct {
	Action  string `json:"action"`
	ID      string `json:"id"`
	Address string `json:"url"`
	Spec    Obj    `json:"spec,omitempty"`
}

func (m Manager) pendingPath() string { return filepath.Join(m.Dir, "pending-mutation") }
func (m Manager) guardPending() error {
	_, e := os.Stat(m.pendingPath())
	if e == nil {
		return errors.New("unresolved mutation; use recover pending after inspecting SMG")
	}
	if !os.IsNotExist(e) {
		return e
	}
	return nil
}
func (m Manager) begin(p Pending) error {
	if e := m.guardPending(); e != nil {
		return e
	}
	return statefile.WriteJSON(m.pendingPath(), p)
}
func (m Manager) end() error { return statefile.Remove(m.pendingPath()) }
func (m Manager) recoverPending(ctx context.Context, confirm bool) error {
	unlock, e := m.lock()
	if e != nil {
		return e
	}
	defer unlock()
	b, e := os.ReadFile(m.pendingPath())
	if e != nil {
		return e
	}
	var p Pending
	if e = json.Unmarshal(b, &p); e != nil {
		return e
	}
	ws, e := m.C.list(ctx, "")
	if e != nil {
		return e
	}
	fmt.Printf("Pending %s for %s (ID %s)\n", p.Action, p.Address, p.ID)
	for _, w := range ws {
		if str(w, "url") == p.Address {
			fmt.Printf("Observed %s status=%s\n", str(w, "id"), str(w, "status"))
		}
	}
	if !confirm {
		return errors.New("inspect job status and gateway logs, then recover pending --confirm; inventory remains invalidated")
	}
	if p.ID != "" {
		w, e := m.C.get(ctx, p.ID)
		if e != nil && !missing(e) {
			return e
		}
		if j, ok := w["job_status"].(map[string]any); ok && str(j, "status") != "failed" {
			return errors.New("job still active")
		}
	}
	return m.end()
}
func (m Manager) create(ctx context.Context, spec Obj) (string, error) {
	unlock, e := m.lock()
	if e != nil {
		return "", e
	}
	defer unlock()
	if e = validateSpec(spec); e != nil {
		return "", e
	}
	address := str(spec, "url")
	if e = m.ensureNoJournal(address); e != nil {
		return "", e
	}
	ws, e := m.C.list(ctx, "")
	if e != nil {
		return "", e
	}
	for _, w := range ws {
		if str(w, "url") == address {
			return "", errors.New("worker URL already registered")
		}
	}
	p := Pending{Action: "create", Address: address, Spec: spec}
	if e = m.begin(p); e != nil {
		return "", e
	}
	if e = removeInventory(m.invPath(address)); e != nil {
		return "", e
	}
	id, e := m.C.submit(ctx, spec)
	if e != nil {
		return id, e
	}
	p.ID = id
	if e = statefile.WriteJSON(m.pendingPath(), p); e != nil {
		return id, e
	}
	if e = m.C.wait(ctx, id, false); e != nil {
		return id, e
	}
	live, e := m.C.get(ctx, id)
	if e != nil {
		return id, e
	}
	if e = m.saveInventory(spec, live); e != nil {
		return id, e
	}
	return id, m.end()
}
func (m Manager) localWorker(ctx context.Context, key string) (Obj, error) {
	ws, e := m.C.list(ctx, "")
	if e != nil {
		return nil, e
	}
	w, e := resolve(ws, key)
	if e != nil {
		return nil, e
	}
	if isPD(w) {
		return nil, pdError
	}
	if str(w, "id") == "" || unsupported(w) {
		return nil, errors.New("unsupported worker ownership/type")
	}
	local, e := m.C.list(ctx, "?origin=local")
	if e != nil {
		return nil, e
	}
	owned, e := resolve(local, str(w, "id"))
	if isPD(owned) {
		return nil, pdError
	}
	if unsupported(owned) || e != nil || str(owned, "id") != str(w, "id") || visibleFingerprint(owned) != visibleFingerprint(w) {
		return nil, errors.New("worker identity or configuration could not be confirmed as local")
	}
	return owned, nil
}
func (m Manager) delete(ctx context.Context, key string) error {
	unlock, e := m.lock()
	if e != nil {
		return e
	}
	defer unlock()
	w, e := m.localWorker(ctx, key)
	if e != nil {
		return e
	}
	address := str(w, "url")
	if e = m.ensureNoJournal(address); e != nil {
		return e
	}
	id := str(w, "id")
	if e = m.begin(Pending{Action: "delete", ID: id, Address: address}); e != nil {
		return e
	}
	if e = removeInventory(m.invPath(address)); e != nil {
		return e
	}
	if e = m.C.remove(ctx, id); e != nil {
		return e
	}
	return m.end()
}
func removeInventory(path string) error {
	if _, e := os.Stat(filepath.Dir(path)); os.IsNotExist(e) {
		return nil
	}
	return statefile.Remove(path)
}
func validatePatch(p Obj) error {
	if len(p) == 0 {
		return errors.New("empty patch")
	}
	for k, v := range p {
		switch k {
		case "priority":
			n, ok := v.(float64)
			if !ok || n != float64(int64(n)) {
				return errors.New("priority must be integer")
			}
		case "cost":
			n, ok := v.(float64)
			if !ok || n <= 0 {
				return errors.New("cost must be positive")
			}
		case "labels", "health":
			o, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("%s must be object", k)
			}
			if k == "labels" {
				for l, a := range o {
					if _, ok := a.(string); !ok || strings.HasPrefix(l, "smg.ai/discovery-") {
						return errors.New("invalid label")
					}
				}
			} else {
				for h, a := range o {
					switch h {
					case "disable_health_check":
						if _, ok := a.(bool); !ok {
							return errors.New("expected boolean")
						}
					case "timeout_secs", "check_interval_secs", "success_threshold", "failure_threshold", "drain_settle_secs":
						n, ok := a.(float64)
						if !ok || n < 0 || n != float64(int64(n)) {
							return errors.New("expected non-negative integer")
						}
					default:
						return fmt.Errorf("unsupported health field %s", h)
					}
				}
			}
		default:
			return fmt.Errorf("unsupported PATCH field %s (use replace with full spec)", k)
		}
	}
	if hasSecret(p) {
		return errors.New("secret-bearing patch unsupported")
	}
	return nil
}
func (m Manager) edit(ctx context.Context, key, method string, spec Obj) error {
	unlock, e := m.lock()
	if e != nil {
		return e
	}
	defer unlock()
	w, e := m.localWorker(ctx, key)
	if e != nil {
		return e
	}
	address := str(w, "url")
	if e = m.ensureNoJournal(address); e != nil {
		return e
	}
	if method == "PATCH" {
		e = validatePatch(spec)
	} else if method == "PUT" {
		e = validateSpec(spec)
		if e == nil && (str(spec, "url") != address || unsupported(spec)) {
			e = errors.New("replacement must keep URL and supported type")
		}
	} else {
		return errors.New("unsupported method")
	}
	if e != nil {
		return e
	}
	id := str(w, "id")
	var merged Obj
	if method == "PATCH" {
		if prior, err := m.loadInventory(w); err == nil && checkSpecMatches(prior, w) == nil {
			merged = mergePatch(prior, spec)
		}
	}
	if e = m.begin(Pending{Action: method, ID: id, Address: address, Spec: spec}); e != nil {
		return e
	} // invalidate authoritative inventory before changing settings
	if e = removeInventory(m.invPath(address)); e != nil {
		return e
	}
	if e = m.C.call(ctx, method, "/workers/"+url.PathEscape(id), spec, nil); e != nil {
		return e
	}
	for {
		live, e := m.C.get(ctx, id)
		if e != nil {
			return e
		}
		if j, ok := live["job_status"].(map[string]any); ok {
			if str(j, "status") == "failed" {
				return errors.New("update failed; inspect SMG logs")
			}
		} else if subset(spec, live) || (method == "PUT" && str(live, "status") == "ready" && checkSpecMatches(spec, live) == nil) {
			if method == "PUT" || merged != nil {
				if merged == nil {
					merged = spec
				}
				if e = m.saveInventory(merged, live); e != nil {
					return e
				}
			}
			return m.end()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}
func (m Manager) loads(ctx context.Context) (Obj, error) {
	if len(m.C.members) > 0 {
		return m.meshData(ctx, "loads")
	}
	var o Obj
	e := m.C.call(ctx, "GET", "/loads", nil, &o)
	if e == nil {
		if _, ok := o["loads"].([]any); !ok {
			e = errors.New("invalid loads response")
		}
	}
	return o, e
}
func (m Manager) models(ctx context.Context) (Obj, error) {
	if len(m.C.members) > 0 {
		return m.meshData(ctx, "data")
	}
	var o Obj
	e := m.C.call(ctx, "GET", "/v1/models", nil, &o)
	return o, e
}
func (m Manager) flush(ctx context.Context) error {
	unlock, e := m.lock()
	if e != nil {
		return e
	}
	defer unlock()
	if e = m.guardPending(); e != nil {
		return e
	}
	var o Obj
	if e = m.C.call(ctx, "POST", "/flush_cache", nil, &o); e != nil {
		return e
	}
	if str(o, "status") != "success" {
		return errors.New("cache flush incomplete; inspect gateway")
	}
	return nil
}

func mergePatch(prior, patch Obj) Obj {
	for k, v := range patch {
		if k == "labels" || k == "health" {
			target, _ := prior[k].(map[string]any)
			if target == nil {
				target = Obj{}
			}
			for key, val := range v.(map[string]any) {
				if k == "labels" && key == "max_num_seqs" {
					delete(target, "max_running_requests")
				}
				if k == "labels" && key == "max_running_requests" {
					delete(target, "max_num_seqs")
				}
				target[key] = val
			}
			prior[k] = target
		} else {
			prior[k] = v
		}
	}
	return prior
}
