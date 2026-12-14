package app

import (
	"errors"
	"maps"
	"sort"
	"strconv"
	"strings"
)

var pdError = errors.New("PD-disaggregated worker excluded from mutations (prefill/decode)")

func rankCount(w Obj) int {
	engine, _ := w["engine_load"].(Obj)
	count := len(loadRows(engine))
	for _, source := range []Obj{w, engine} {
		if n, ok := source["dp_rank_count"].(float64); ok && int(n) > count {
			count = int(n)
		}
	}
	return count
}

func workerType(w Obj) string {
	engine, _ := w["engine_load"].(Obj)
	roles := map[string]bool{}
	for _, rank := range loadRows(engine) {
		roles[strings.ToLower(str(rank, "worker_type"))] = true
	}
	switch {
	case roles["prefill"] && roles["decode"]:
		return "prefill/decode"
	case roles["prefill"]:
		return "prefill"
	case roles["decode"]:
		return "decode"
	}
	if kind := str(w, "worker_type"); kind != "" {
		return strings.ToLower(kind)
	}
	if roles["regular"] {
		return "regular"
	}
	return "-"
}

func isPD(w Obj) bool {
	switch workerType(w) {
	case "prefill", "decode", "prefill/decode":
		return true
	}
	return str(w, "pd_pairing") != ""
}

func pdRows(workers []Obj) []Obj {
	var rows []Obj
	for _, w := range workers {
		registrations, ok := w["members"].(map[string]Obj)
		if !ok {
			registrations = map[string]Obj{"": w}
		}
		for member, registration := range registrations {
			engine, _ := registration["engine_load"].(Obj)
			for i, rank := range loadRows(engine) {
				role := strings.ToLower(str(rank, "worker_type"))
				if role != "prefill" && role != "decode" {
					continue
				}
				row := maps.Clone(rank)
				row["worker"] = str(registration, "url")
				row["member"] = member
				row["worker_type"] = role
				if row["dp_rank"] == nil {
					row["dp_rank"] = i
				}
				rows = append(rows, row)
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a["worker_type"] != b["worker_type"] {
			return a["worker_type"] == "prefill"
		}
		if a["member"] != b["member"] {
			return str(a, "member") < str(b, "member")
		}
		if a["worker"] != b["worker"] {
			return str(a, "worker") < str(b, "worker")
		}
		left, _ := strconv.Atoi(cell(a, "dp_rank"))
		right, _ := strconv.Atoi(cell(b, "dp_rank"))
		return left < right
	})
	return rows
}
func rankDisplay(w Obj) string {
	if count := rankCount(w); count > 0 {
		return strconv.Itoa(count)
	}
	return "-"
}
