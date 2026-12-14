package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Eskelai/smgctl/internal/statefile"
)

type Obj = map[string]any

func str(o Obj, k string) string { s, _ := o[k].(string); return s }

type APIError struct{ Code int }

func (e APIError) Error() string { return fmt.Sprintf("SMG HTTP %d", e.Code) }
func missing(e error) bool       { var a APIError; return errors.As(e, &a) && a.Code == 404 }

type Client struct {
	alwaysAuth         bool
	warn               func(string)
	members            []meshMember
	upstream           *string
	Base, Token        string
	Username, Password string
	HTTP               *http.Client
}

func (c Client) call(ctx context.Context, method, path string, body any, out any) error {
	var r io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return e
		}
		r = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, c.Base+path, r)
	if e != nil {
		return e
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
	} else if c.Token != "" && (c.alwaysAuth || path != "/v1/models" && path != "/loads" && path != "/health") {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	res, e := c.HTTP.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if c.upstream != nil {
		*c.upstream = safeText(res.Header.Get("X-Upstream"))
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return APIError{res.StatusCode}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out)
}
func (c Client) list(ctx context.Context, q string) ([]Obj, error) {
	var r struct {
		Workers []Obj `json:"workers"`
	}
	e := c.call(ctx, "GET", "/workers"+q, nil, &r)
	if e == nil && r.Workers == nil {
		return nil, errors.New("invalid workers response: missing workers array")
	}
	return r.Workers, e
}
func (c Client) get(ctx context.Context, id string) (Obj, error) {
	var o Obj
	e := c.call(ctx, "GET", "/workers/"+url.PathEscape(id), nil, &o)
	return o, e
}
func (c Client) wait(ctx context.Context, id string, remove bool) error {
	for {
		w, e := c.get(ctx, id)
		if remove && missing(e) {
			return nil
		}
		if e != nil {
			return e
		}
		if j, ok := w["job_status"].(map[string]any); ok && str(j, "status") == "failed" {
			return errors.New("worker job failed; inspect SMG logs")
		}
		if !remove && str(w, "status") == "failed" {
			return errors.New("worker failed; inspect SMG logs")
		}
		if !remove && str(w, "status") == "ready" && w["job_status"] == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}
func (c Client) submit(ctx context.Context, spec Obj) (string, error) {
	var o Obj
	e := c.call(ctx, "POST", "/workers", spec, &o)
	if e != nil {
		return "", e
	}
	id := str(o, "worker_id")
	if id == "" {
		return "", errors.New("missing worker_id; inspect gateway")
	}
	return id, nil
}
func (c Client) add(ctx context.Context, spec Obj) (string, error) {
	id, e := c.submit(ctx, spec)
	if e != nil {
		return id, e
	}
	return id, c.wait(ctx, id, false)
}
func (c Client) remove(ctx context.Context, id string) error {
	if e := c.call(ctx, "DELETE", "/workers/"+url.PathEscape(id), nil, nil); e != nil {
		return e
	}
	return c.wait(ctx, id, true)
}
func name(w Obj) string {
	if labels, ok := w["labels"].(map[string]any); ok {
		if n := str(labels, "name"); n != "" {
			return n
		}
	}
	u, e := url.Parse(str(w, "url"))
	if e == nil && u.Hostname() != "" {
		if suffix := strings.TrimRight(u.EscapedPath(), "/"); suffix != "" {
			return u.Hostname() + suffix
		}
		return u.Hostname()
	}
	return str(w, "url")
}
func matchesWorker(w Obj, key string) bool {
	if key == "" {
		return false
	}
	if key == str(w, "id") || key == str(w, "url") || key == name(w) {
		return true
	}
	u, err := url.Parse(str(w, "url"))
	if err != nil {
		return false
	}
	suffix := strings.TrimRight(u.EscapedPath(), "/")
	if suffix == "" {
		return false
	}
	return key == u.Hostname()+suffix || key == path.Base(suffix)
}

func resolve(ws []Obj, key string) (Obj, error) {
	var found []Obj
	for _, w := range ws {
		if matchesWorker(w, key) {
			found = append(found, w)
		}
	}
	if len(found) != 1 {
		return nil, fmt.Errorf("expected one worker matching %q, found %d; use full URL or ID", key, len(found))
	}
	return found[0], nil
}

type Record struct {
	APIKeyEnv    string   `json:"api_key_env,omitempty"`
	EngineLabels []string `json:"engine_labels,omitempty"`
	ID           string   `json:"previous_id"`
	Spec         Obj      `json:"spec"`
	Phase        string   `json:"phase"`
	NewID        string   `json:"new_id,omitempty"`
}
type Manager struct {
	C   Client
	Dir string
}

func (m Manager) path(id string) string {
	return filepath.Join(m.Dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(id))))
}
func (m Manager) records() ([]Record, error) {
	es, e := os.ReadDir(m.Dir)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var out []Record
	for _, f := range es {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		b, e := os.ReadFile(filepath.Join(m.Dir, f.Name()))
		if e != nil {
			return nil, e
		}
		var r Record
		if e = json.Unmarshal(b, &r); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, nil
}
func (m Manager) save(r Record) error {
	return statefile.WriteJSON(m.path(r.ID), r)
}
func (m Manager) prepareCordon(ctx context.Context, key string, spec Obj, env string) (Record, error) {
	w, e := m.localWorker(ctx, key)
	if e != nil {
		return Record{}, e
	}
	id := str(w, "id")
	if id == "" || str(w, "status") != "ready" {
		return Record{}, errors.New("worker must be ready with an ID")
	}
	if spec == nil {
		spec, e = m.loadInventory(w)
		if e != nil {
			return Record{}, e
		}
	}
	if spec == nil || str(spec, "url") != str(w, "url") {
		return Record{}, errors.New("provide original complete registration spec with --spec; URL must match")
	}
	if str(w, "worker_type") != "regular" || unsupported(w) || unsupported(spec) {
		return Record{}, errors.New("only locally managed regular workers can be cordoned")
	}
	if e = validateSpec(spec); e != nil {
		return Record{}, e
	}
	if e = checkSpecMatches(spec, w); e != nil {
		return Record{}, e
	}
	rs, e := m.records()
	if e != nil {
		return Record{}, e
	}
	for _, r := range rs {
		if str(r.Spec, "url") == str(spec, "url") {
			return Record{}, errors.New("existing pause journal; reconcile manually")
		}
	}

	return Record{ID: id, Spec: spec, Phase: "Cordoning", APIKeyEnv: env, EngineLabels: engineLabelKeys(w, spec)}, nil
}

func (m Manager) deregister(ctx context.Context, r Record) error {
	if e := m.save(r); e != nil {
		return e
	}
	if e := m.C.remove(ctx, r.ID); e != nil {
		return fmt.Errorf("pause not confirmed; journal retained: %w", e)
	}
	r.Phase = "Paused"
	return m.save(r)
}

func (m Manager) resume(ctx context.Context, r Record, body Obj) error {
	r.Phase = "Resuming"
	if e := m.save(r); e != nil {
		return e
	}
	id, e := m.C.submit(ctx, body)
	if e == nil {
		r.NewID = id
		e = m.save(r)
		if e == nil {
			e = m.C.wait(ctx, id, false)
		}
	}
	if e != nil {
		return fmt.Errorf("resume not confirmed (new ID %s); journal retained: %w", id, e)
	}
	live, e := m.verifyResume(ctx, r)
	if e != nil {
		return e
	}
	return m.finishResume(r, live)
}
func (m Manager) rows(ctx context.Context) ([]Obj, error) {
	if len(m.C.members) > 0 {
		return m.meshRows(ctx)
	}
	ws, e := m.C.list(ctx, "")
	if e != nil {
		return nil, e
	}
	rs, e := m.records()
	if e != nil {
		return nil, e
	}
	for _, r := range rs {
		exists := false
		for _, w := range ws {
			if str(w, "url") == str(r.Spec, "url") {
				w["local_phase"] = r.Phase
				if r.Phase == "Paused" {
					w["local_phase"] = "Conflict"
				}
				exists = true
			}
		}
		if !exists {
			w := Obj{"id": r.ID, "url": str(r.Spec, "url"), "worker_type": "regular", "status": r.Phase, "local_phase": r.Phase, "labels": r.Spec["labels"], "models": r.Spec["models"]}
			ws = append(ws, w)
		}
	}
	return ws, nil
}
func readSpec(path string) (Obj, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var o Obj
	e = decodeManifest(b, &o)
	if e == nil && o == nil {
		e = errors.New("manifest must be an object")
	}
	return o, e
}
