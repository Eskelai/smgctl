package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type meshMember struct {
	name    string
	manager Manager
}

func (g Gateway) display() string {
	if len(g.Members) > 0 {
		return strings.Join(g.Members, ",")
	}
	return g.Server
}

func (c Config) validateMesh(name string) error {
	g := c.Contexts[name]
	if len(g.Members) < 2 || g.Server != "" {
		return errors.New("mesh requires at least two direct contexts")
	}
	seen := map[string]bool{}
	for _, member := range g.Members {
		child, ok := c.Contexts[member]
		if !ok || member == "" || len(child.Members) > 0 {
			return fmt.Errorf("unknown or nested mesh member %q", member)
		}
		base, err := normalizeServer(child.Server)
		if err != nil {
			return err
		}
		if seen[base] {
			return fmt.Errorf("duplicate gateway %s", base)
		}
		seen[base] = true
	}
	return nil
}

// Group by exact URL. Preserve each member's own registration and pause state.
func (m Manager) meshRows(ctx context.Context) ([]Obj, error) {
	grouped := map[string]Obj{}
	result := []Obj{}
	for _, member := range m.C.members {
		child := member.manager
		var upstream string
		child.C.upstream = &upstream
		workers, err := child.rows(ctx)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", member.name, err)
		}
		for _, w := range workers {
			address := str(w, "url")
			if address == "" {
				return nil, fmt.Errorf("%s: missing worker URL", member.name)
			}
			row := grouped[address]
			if row == nil {
				row = Obj{"url": address, "members": map[string]Obj{}, "labels": w["labels"], "worker_type": workerType(w), "status": status(w)}
				grouped[address] = row
				result = append(result, row)
			}
			entries := row["members"].(map[string]Obj)
			if entries[member.name] != nil {
				return nil, fmt.Errorf("%s: multiple registrations for %s", member.name, address)
			}
			if upstream != "" {
				w["upstream"] = upstream
			}
			entries[member.name] = w
			if status(w) != str(row, "status") {
				row["status"] = "diverged"
			}
			if workerType(w) != str(row, "worker_type") {
				row["worker_type"] = "mixed"
			}
			if str(w, "local_phase") != "" {
				row["has_journal"] = true
			}
		}
	}
	for _, row := range result {
		entries := row["members"].(map[string]Obj)
		var summary []string
		for _, member := range m.C.members {
			w := entries[member.name]
			state := "absent"
			if w == nil {
				entries[member.name] = nil
				row["status"] = "diverged"
			} else {
				state = status(w)
				if upstream := str(w, "upstream"); upstream != "" {
					state += "@" + upstream
				}
			}
			summary = append(summary, member.name+"="+state)
		}
		row["membership"] = strings.Join(summary, " ")
	}
	return result, nil
}

func (m Manager) meshData(ctx context.Context, field string) (Obj, error) {
	items := []any{}
	for _, member := range m.C.members {
		child := member.manager
		var upstream string
		child.C.upstream = &upstream
		var data Obj
		var err error
		if field == "loads" {
			data, err = child.loads(ctx)
		} else {
			data, err = child.models(ctx)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", member.name, err)
		}
		rows, ok := data[field].([]any)
		if !ok {
			return nil, fmt.Errorf("%s: invalid %s response", member.name, field)
		}
		for _, raw := range rows {
			row, ok := raw.(Obj)
			if !ok {
				return nil, fmt.Errorf("%s: invalid %s row", member.name, field)
			}

			row["member"] = member.name
			if upstream != "" {
				row["upstream"] = upstream
			}
			items = append(items, row)
		}
	}
	return Obj{field: items, "version": "mesh"}, nil
}

func workerIDs(row Obj) string {
	members, ok := row["members"].(map[string]Obj)
	if !ok {
		return cell(row, "id")
	}
	var ids []string
	for member, worker := range members {
		if worker != nil {
			ids = append(ids, safeText(member)+"="+cell(worker, "id"))
		}
	}
	sort.Strings(ids)
	return strings.Join(ids, " ")
}

func memberPrefix(row Obj) string {
	member := str(row, "member")
	if member == "" {
		return ""
	}
	if upstream := str(row, "upstream"); upstream != "" {
		member += "@" + upstream
	}
	return safeText(member) + "/"
}
