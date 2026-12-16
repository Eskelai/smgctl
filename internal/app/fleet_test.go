package app

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestFleetRolesAndPaths(t *testing.T) {
	var workers []Obj
	for _, role := range []string{"decode", "prefill"} {
		var loads []any
		for i := range 8 {
			loads = append(loads, Obj{"dp_rank": float64(i), "worker_type": role})
		}
		w := Obj{"id": role, "url": "http://workers.example.test/" + role, "worker_type": "regular", "engine_load": Obj{"loads": loads, "dp_rank_count": float64(8)}}
		if workerType(w) != role || !unsupported(w) || rankDisplay(w) != "8" {
			t.Fatal(w)
		}
		workers = append(workers, w)
	}
	u := newUI(context.Background(), Config{}, Manager{}, "lab", Options{})
	u.apply(Snapshot{Workers: workers, At: time.Now()})
	u.navigate("pd")
	rows := u.rows()
	if len(rows) != 16 || str(rows[0], "worker_type") != "prefill" || str(rows[8], "worker_type") != "decode" || !strings.Contains(u.render(), "rank:") {
		t.Fatal(u.render())
	}
	w, err := resolve(workers, "prefill")
	if err != nil || !strings.HasSuffix(workerNameCell(w, 19), "/prefill") {
		t.Fatal(w, err)
	}
	if _, err := resolve(append(workers, Obj{"url": "http://other/prefill"}), "prefill"); err == nil {
		t.Fatal("ambiguous path accepted")
	}
}

func TestResumeMetadata(t *testing.T) {
	r := Record{APIKeyEnv: "KEY", EngineLabels: []string{"engine"}, Spec: Obj{"labels": Obj{"name": "w1"}}}
	w := Obj{"labels": Obj{"name": "w1"}, "models": []any{Obj{"id": "configured"}}}
	if metadataPresent(r, w) {
		t.Fatal("missing engine label hidden by configured metadata")
	}
	w["labels"] = Obj{"engine": "sglang"}
	if !metadataPresent(r, w) {
		t.Fatal("missing recovered engine label")
	}
}
