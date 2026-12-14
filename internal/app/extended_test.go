package app

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Eskelai/smgctl/internal/statefile"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLockAndCrashJournal(t *testing.T) {
	m := Manager{Dir: t.TempDir()}
	release, e := m.lock()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = m.lock(); e == nil {
		t.Fatal("concurrent lock accepted")
	}
	release()
	release, e = m.lock()
	if e != nil {
		t.Fatal(e)
	}
	release()
	if e = m.save(Record{ID: "old", Spec: Obj{"url": "http://w:8000"}, Phase: "Cordoning"}); e != nil {
		t.Fatal(e)
	}
	r, e := m.records()
	if e != nil || len(r) != 1 || r[0].Phase != "Cordoning" {
		t.Fatal(r, e)
	}
	info, e := os.Stat(m.path("old"))
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("journal permissions", info, e)
	}
}
func TestReconcileNoReplay(t *testing.T) {
	ctx := context.Background()
	live := false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("recovery sent mutation")
			w.WriteHeader(500)
			return
		}
		ws := []Obj{}
		if live {
			ws = append(ws, Obj{"id": "new", "url": "http://w:8000", "status": "ready", "priority": 75})
		}
		if r.URL.Path == "/workers" {
			json.NewEncoder(w).Encode(Obj{"workers": ws})
			return
		}
		if live && r.URL.Path == "/workers/new" {
			json.NewEncoder(w).Encode(ws[0])
			return
		}
		w.WriteHeader(404)
	}))
	defer s.Close()
	m := Manager{Client{Base: s.URL, HTTP: s.Client()}, t.TempDir()}
	r := Record{ID: "old", Spec: Obj{"url": "http://w:8000", "priority": 75}, Phase: "Cordoning"}
	if e := m.save(r); e != nil {
		t.Fatal(e)
	}
	if e := m.reconcile(ctx, "w", false, false); e != nil {
		t.Fatal(e)
	}
	rs, _ := m.records()
	if rs[0].Phase != "Paused" {
		t.Fatal(rs)
	}
	r.Phase = "Resuming"
	r.NewID = "new"
	m.save(r)
	if e := m.reconcile(ctx, "w", false, false); e == nil {
		t.Fatal("ambiguous absence accepted")
	}
	if e := m.reconcile(ctx, "w", true, false); e != nil {
		t.Fatal(e)
	}
	r.Phase = "Resuming"
	m.save(r)
	live = true
	if e := m.reconcile(ctx, "w", false, false); e != nil {
		t.Fatal(e)
	}
	rs, _ = m.records()
	if len(rs) != 0 {
		t.Fatal(rs)
	}
}
func TestPendingBlocksMutations(t *testing.T) {
	m := Manager{Dir: t.TempDir()}
	if e := m.begin(Pending{Action: "create", Address: "http://w:8000"}); e != nil {
		t.Fatal(e)
	}
	if e := m.guardPending(); e == nil {
		t.Fatal("missing guard")
	}
	if e := m.begin(Pending{}); e == nil {
		t.Fatal("overwrote journal")
	}
	if e := m.end(); e != nil {
		t.Fatal(e)
	}
	if e := m.guardPending(); e != nil {
		t.Fatal(e)
	}
}
func TestValidation(t *testing.T) {
	for _, p := range []Obj{{"overload": Obj{}}, {"cost": -1.0}, {"priority": 1.2}, {"labels": Obj{"smg.ai/discovery-owner": "x"}}} {
		if validatePatch(p) == nil {
			t.Fatal(p)
		}
	}
	if e := validatePatch(Obj{"priority": 70.0, "health": Obj{"drain_settle_secs": 10.0}}); e != nil {
		t.Fatal(e)
	}
	for _, p := range []Obj{{"url": "http://u:p@w:8000"}, {"url": "http://w:8000", "api_key": "x"}, {"url": "http://w:8000", "secret": Obj{"x": 1}}} {
		if validateSpec(p) == nil {
			t.Fatal(p)
		}
	}
	p := mergePatch(Obj{"labels": Obj{"max_num_seqs": "32", "x": "y"}, "priority": 50}, Obj{"labels": Obj{"max_running_requests": "64"}})
	l := p["labels"].(Obj)
	if l["max_num_seqs"] != nil || l["x"] != "y" {
		t.Fatal(p)
	}
}
func TestContextIsolation(t *testing.T) {
	t.Setenv("SMGCTL_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("TOKEN_A", "abc")
	c := Config{Current: "a", Contexts: map[string]Gateway{"a": {Server: "https://a.example", TokenEnv: "TOKEN_A"}, "b": {Server: "https://b.example"}}}
	if e := statefile.WriteJSON(configPath(), c); e != nil {
		t.Fatal(e)
	}
	c, e := loadConfig()
	if e != nil {
		t.Fatal(e)
	}
	d := t.TempDir()
	a, n, e := managerFor(c, "", "", d, time.Second)
	if e != nil || n != "a" || a.C.Token != "abc" {
		t.Fatal(n, e)
	}
	b, _, e := managerFor(c, "b", "", d, time.Second)
	if e != nil || a.Dir == b.Dir || b.C.Token != "" {
		t.Fatal(e)
	}
}
func TestUISelectionAndConfirmation(t *testing.T) {
	u := newUI(context.Background(), Config{}, Manager{}, "test", Options{Timeout: time.Second, Interval: time.Second})
	a := Obj{"id": "a", "url": "http://a:1"}
	b := Obj{"id": "b", "url": "http://b:1"}
	u.apply(Snapshot{Workers: []Obj{a, b}, At: time.Now()})
	u.key("j")
	if u.Selected != "b" {
		t.Fatal(u.Selected)
	}
	u.key("c")
	u.apply(Snapshot{Workers: []Obj{a}, At: time.Now()})
	if str(u.Target, "id") != "b" || u.Selected != "a" {
		t.Fatal("confirmation target changed")
	}
	u.key("n")
	u.key(":")
	for _, k := range "loads" {
		u.key(string(k))
	}
	u.key("enter")
	if u.ViewName != "loads" {
		t.Fatal(u.ViewName)
	}
	u.Generation = 2
	u.apply(Snapshot{Generation: 1, Err: errors.New("old")})
	if u.Snap.Err != nil {
		t.Fatal("old context response accepted")
	}
	u.Opt.ReadOnly = true
	if u.start("delete", a, "") != nil {
		t.Fatal("read only mutation")
	}
}
func TestArgsAndMissingMetrics(t *testing.T) {
	if e := entrypoint(context.Background(), []string{"get", "wk", "--nonsense"}); e == nil {
		t.Fatal("bad flag")
	}
	if ratio(Obj{}, "token_usage") != "-" {
		t.Fatal("missing not represented")
	}
	if strings.Contains(safeText("a\x1b[2J"), "\x1b") {
		t.Fatal("escape not filtered")
	}
}
func TestInventoryDrift(t *testing.T) {
	m := Manager{Dir: t.TempDir()}
	w := Obj{"id": "id1", "url": "http://w:8000", "priority": 50.0, "status": "ready", "load": 3.0}
	spec := Obj{"url": w["url"], "priority": 50.0}
	if e := m.saveInventory(spec, w); e != nil {
		t.Fatal(e)
	}
	w["load"] = 10.0
	if _, e := m.loadInventory(w); e != nil {
		t.Fatal(e)
	}
	w["priority"] = 60.0
	if _, e := m.loadInventory(w); e == nil {
		t.Fatal("drift accepted")
	}
	w["priority"] = 50.0
	w["id"] = "id2"
	if _, e := m.loadInventory(w); e == nil {
		t.Fatal("changed identity accepted")
	}
}

func TestManifestReview(t *testing.T) {
	u := newUI(context.Background(), Config{}, Manager{}, "lab", Options{})
	u.apply(Snapshot{Workers: []Obj{{"id": "a", "url": "http://a:8000"}}, At: time.Now()})
	for _, tc := range []struct{ key, input, want, field string }{
		{"a", `{"url":"http://new:8000"}`, "Confirm create http://new:8000", `"url": "http://new:8000"`},
		{"e", `{"priority":75}`, "Confirm patch http://a:8000", `"priority": 75`},
	} {
		u.key(tc.key)
		u.Input = tc.input
		u.key("enter")
		view := u.render()
		if !strings.Contains(view, tc.want) || !strings.Contains(view, tc.field) {
			t.Fatal(view)
		}
		u.key("n")
	}
}

func TestBasicAuthContext(t *testing.T) {
	t.Setenv("SMGCTL_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("SMG_TOKEN", "unrelated")
	t.Setenv("TEST_PASSWORD", "test:password")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok || user != "operator" || password != "test:password" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	ctx := context.Background()
	args := []string{"config", "set-context", "protected", "--server", server.URL, "--username", "operator", "--password-env", "TEST_PASSWORD"}
	if err := entrypoint(ctx, args); err != nil {
		t.Fatal(err)
	}
	if err := entrypoint(ctx, append(args, "--token-env", "SMG_TOKEN")); err == nil {
		t.Fatal("mixed authentication accepted")
	}
	raw, err := os.ReadFile(configPath())
	if err != nil || strings.Contains(string(raw), "test:password") {
		t.Fatal("expected password-free config", err)
	}
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	manager, _, err := managerFor(cfg, "protected", "", "", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/workers", "/loads", "/v1/models"} {
		if err := manager.C.call(ctx, "GET", path, nil, nil); err != nil {
			t.Fatal(path, err)
		}
	}
	t.Setenv("TEST_PASSWORD", "")
	if _, _, err := managerFor(cfg, "protected", "", "", time.Second); err == nil {
		t.Fatal("missing password accepted")
	}
}
