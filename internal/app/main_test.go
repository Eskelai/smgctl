package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLifecycle(t *testing.T) {
	spec := Obj{"url": "http://gpu1:8000", "worker_type": "regular", "priority": 75, "overload": Obj{"waiting_requests": 32}}
	worker := Obj{"id": "old", "url": spec["url"], "worker_type": "regular", "status": "ready"}
	var posted Obj
	phase := 0
	failDelete := false
	discovery := false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		send := func(o any) { json.NewEncoder(w).Encode(o) }
		switch {
		case r.Method == "GET" && r.URL.Path == "/workers":
			ws := []Obj{}
			if worker != nil && !(discovery && r.URL.Query().Get("origin") == "local") {
				ws = append(ws, worker)
			}
			send(Obj{"workers": ws})
		case r.Method == "DELETE" && r.URL.Path == "/workers/old":
			if failDelete {
				w.WriteHeader(503)
				return
			}
			phase = 1
			w.WriteHeader(202)
			send(Obj{"worker_id": "old"})
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/workers/"):
			if phase == 1 {
				phase = 2
				send(Obj{"status": "draining"})
				return
			}
			if phase == 2 {
				worker = nil
				w.WriteHeader(404)
				return
			}
			if phase == 3 {
				phase = 4
				send(Obj{"status": "pending", "job_status": Obj{"status": "processing"}})
				return
			}
			if worker == nil {
				w.WriteHeader(404)
				return
			}
			send(worker)
		case r.Method == "POST" && r.URL.Path == "/workers":
			json.NewDecoder(r.Body).Decode(&posted)
			worker = Obj{"id": "new", "url": posted["url"], "status": "ready", "worker_type": "regular"}
			phase = 3
			w.WriteHeader(202)
			send(Obj{"worker_id": "new"})
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	m := Manager{Client{Base: s.URL, Token: "test", HTTP: s.Client()}, t.TempDir()}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	discovery = true
	if e := m.cordon(ctx, "gpu1", spec); e == nil {
		t.Fatal("discovered worker accepted")
	}
	discovery = false
	if e := m.cordon(ctx, "gpu1", nil); e == nil {
		t.Fatal("missing spec accepted")
	}
	if e := m.cordon(ctx, "gpu1", spec); e != nil {
		t.Fatal(e)
	}
	rows, e := m.rows(ctx)
	if e != nil || len(rows) != 1 || str(rows[0], "status") != "Paused" {
		t.Fatalf("paused row: %v %v", rows, e)
	}
	if e = m.uncordon(ctx, "gpu1"); e != nil {
		t.Fatal(e)
	}
	a, _ := json.Marshal(spec)
	b, _ := json.Marshal(posted)
	if string(a) != string(b) {
		t.Fatalf("spec mismatch: %s vs %s", a, b)
	}
	rs, e := m.records()
	if e != nil || len(rs) != 0 {
		t.Fatal("journal not cleared", rs, e)
	}
	rows, e = m.rows(ctx)
	if e != nil || len(rows) != 1 || str(rows[0], "id") != "new" {
		t.Fatal(rows, e)
	}
	worker["id"] = "old"
	failDelete = true
	if e = m.cordon(ctx, "gpu1", spec); e == nil {
		t.Fatal("expected delete failure")
	}
	rs, e = m.records()
	if e != nil || len(rs) != 1 || rs[0].Phase != "Cordoning" {
		t.Fatal("journal lost", rs, e)
	}
	if e = m.uncordon(ctx, "gpu1"); e == nil {
		t.Fatal("unsafe retry allowed")
	}
}
func TestResolveAmbiguous(t *testing.T) {
	_, e := resolve([]Obj{{"url": "http://gpu:1"}, {"url": "http://gpu:2"}}, "gpu")
	if e == nil {
		t.Fatal("ambiguous name accepted")
	}
}
