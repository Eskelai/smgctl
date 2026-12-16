package app

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

type Snapshot struct {
	LoadUpstream, ModelUpstream string
	Upstream                    string
	Workers                     []Obj
	Loads, Models               Obj
	Err, LoadErr, ModelErr      error
	At                          time.Time
	Generation                  int
}
type Result struct {
	Err        error
	Generation int
	Message    string
}
type UI struct {
	previousView                                            string
	viewPositions                                           map[string]viewPosition
	Root                                                    context.Context
	Config                                                  Config
	M                                                       Manager
	Context                                                 string
	Opt                                                     Options
	Generation, Width, Height                               int
	ViewName, Filter, Input, Mode, Selected, Notice, Action string
	Target                                                  Obj
	Snap                                                    Snapshot
	Busy, Refreshing, Quit                                  bool
	Cancel                                                  context.CancelFunc
}

func newUI(root context.Context, c Config, m Manager, n string, o Options) *UI {
	return &UI{Root: root, Config: c, M: m, Context: n, Opt: o, Width: 100, Height: 25, ViewName: "workers"}
}
func (u *UI) fetch() func() Snapshot {
	if u.Refreshing {
		return nil
	}
	u.Refreshing = true
	m, g := u.M, u.Generation
	ctx, cancel := context.WithTimeout(u.Root, 15*time.Second)
	u.Cancel = cancel
	return func() Snapshot {
		defer cancel()
		s := Snapshot{Generation: g, At: time.Now()}
		m.C.upstream = &s.Upstream
		s.Workers, s.Err = m.rows(ctx)
		m.C.upstream = &s.LoadUpstream
		s.Loads, s.LoadErr = m.loads(ctx)
		m.C.upstream = &s.ModelUpstream
		s.Models, s.ModelErr = m.models(ctx)
		return s
	}
}
func (u *UI) apply(s Snapshot) {
	if s.Generation != u.Generation {
		return
	}
	u.Refreshing = false
	if s.Err != nil {
		s.Workers = u.Snap.Workers
		s.Upstream = u.Snap.Upstream
	}
	if s.LoadErr != nil {
		s.Loads = u.Snap.Loads
		s.LoadUpstream = u.Snap.LoadUpstream
	}
	if s.ModelErr != nil {
		s.Models = u.Snap.Models
		s.ModelUpstream = u.Snap.ModelUpstream
	}
	u.Snap = s
	u.ensureSelection()
}
func (u *UI) rows() []Obj {
	var rows []Obj
	switch u.ViewName {
	case "workers", "paused":
		for _, w := range filtered(u.Snap.Workers, "") {
			if u.ViewName == "paused" && str(w, "local_phase") == "" && w["has_journal"] != true {
				continue
			}
			rows = append(rows, w)
		}
	case "pd":
		rows = pdRows(u.Snap.Workers)
	case "loads":
		rows = loadRows(u.Snap.Loads)
	case "models":
		if a, ok := u.Snap.Models["data"].([]any); ok {
			for _, v := range a {
				if o, ok := v.(map[string]any); ok {
					rows = append(rows, o)
				}
			}
		}
	case "ctx":
		keys := []string{}
		for k := range u.Config.Contexts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			rows = append(rows, Obj{"id": k, "url": u.Config.Contexts[k].display()})
		}
	}
	out := []Obj{}
	for _, w := range rows {
		b, _ := json.Marshal(w)
		if strings.Contains(strings.ToLower(string(b)), strings.ToLower(u.Filter)) {
			out = append(out, w)
		}
	}
	return out
}
func identity(w Obj) string {
	if w["members"] != nil {
		return str(w, "url")
	}
	if x := str(w, "url"); x != "" && str(w, "id") != "" {
		return str(w, "id")
	}
	if x := str(w, "worker"); x != "" {
		return memberPrefix(w) + x + "/" + str(w, "worker_type") + "/" + cell(w, "dp_rank")
	}
	return memberPrefix(w) + str(w, "id")
}
func (u *UI) ensureSelection() {
	rs := u.rows()
	for _, r := range rs {
		if identity(r) == u.Selected {
			return
		}
	}
	u.Selected = ""
	if len(rs) > 0 {
		u.Selected = identity(rs[0])
	}
}
func (u *UI) move(d int) {
	rs := u.rows()
	if len(rs) == 0 {
		return
	}
	i := 0
	for j, w := range rs {
		if identity(w) == u.Selected {
			i = j
			break
		}
	}
	i += d
	if i < 0 {
		i = 0
	}
	if i >= len(rs) {
		i = len(rs) - 1
	}
	u.Selected = identity(rs[i])
}
func (u *UI) chosen() Obj {
	for _, w := range u.rows() {
		if identity(w) == u.Selected {
			return w
		}
	}
	return nil
}
func (u *UI) navigate(s string) {
	switch s {
	case "wk", "worker", "workers":
		s = "workers"
	case "ctx", "contexts", "gateways":
		s = "ctx"
	case "maintenance":
		s = "paused"
	case "paused", "loads", "models", "pd":
	case "q", "quit":
		u.Quit = true
		return
	default:
		u.Notice = "Unknown view: " + s
		return
	}
	u.showView(s)
}
func (u *UI) switchContext(n string) {
	if u.Busy {
		u.Notice = "Operation running; wait before switching"
		return
	}
	m, name, e := managerFor(u.Config, n, "", u.Opt.State, 15*time.Second)
	if e != nil {
		u.Notice = e.Error()
		return
	}
	if u.Cancel != nil {
		u.Cancel()
	}
	u.Generation++
	u.Refreshing = false
	u.M = m
	u.Context = name
	u.Snap = Snapshot{}
	u.ViewName, u.previousView = "workers", ""
	u.Filter, u.Selected = "", ""
	u.viewPositions = nil
	u.Notice = ""
}
func (u *UI) start(action string, w Obj, input string) func() Result {
	if action != "create" && str(w, "id") == "" {
		u.Notice = "No worker selected"
		return nil
	}
	if u.Opt.ReadOnly || u.Busy || u.Snap.Err != nil || u.Snap.At.IsZero() {
		u.Notice = "Mutation blocked: read-only, busy or stale data"
		return nil
	}
	if time.Since(u.Snap.At) > 30*time.Second {
		u.Notice = "Refresh before mutating stale data"
		return nil
	}
	m, g, id, root, timeout := u.M, u.Generation, str(w, "id"), u.Root, u.Opt.Timeout
	u.Busy = true
	u.Notice = action + " in progress…"
	return func() Result {
		ctx, cancel := context.WithTimeout(root, timeout)
		defer cancel()
		var e error
		var warning string
		m.C.warn = func(msg string) { warning = msg }
		switch action {
		case "cordon":
			e = m.cordon(ctx, id, nil)
		case "uncordon":
			e = m.uncordon(ctx, id)
		case "delete":
			e = m.delete(ctx, id)
		case "reconcile":
			e = m.reconcile(ctx, id, false, false)
		case "patch":
			var p Obj
			e = json.Unmarshal([]byte(input), &p)
			if e == nil {
				e = m.edit(ctx, id, "PATCH", p)
			}
		case "create":
			var p Obj
			e = json.Unmarshal([]byte(input), &p)
			if e == nil {
				_, e = m.create(ctx, p)
			}
		}
		if warning != "" {
			return Result{e, g, warning}
		}
		return Result{e, g, action + " completed"}
	}
}
func (u *UI) done(r Result) {
	if r.Generation != u.Generation {
		return
	}
	u.Busy = false
	u.Notice = r.Message
	if r.Err != nil {
		u.Notice = "Error: " + r.Err.Error()
	}
}

// Key handles state transitions only; returned functions perform I/O outside the event loop.
func (u *UI) key(k string) func() Result {
	if k == "ctrl+c" {
		u.Quit = true
		return nil
	}
	if u.Mode == "confirm" {
		if k == "y" {
			w := u.Target
			a := u.Action
			u.Mode = ""
			return u.start(a, w, u.Input)
		}
		if k == "n" || k == "esc" {
			u.Mode = ""
		}
		return nil
	}
	if u.Mode == "detail" || u.Mode == "help" {
		if k == "esc" || k == "q" || k == "enter" {
			u.Mode = ""
		}
		return nil
	}
	if u.Mode != "" {
		switch k {
		case "esc":
			u.Mode = ""
			u.Input = ""
		case "backspace":
			r := []rune(u.Input)
			if len(r) > 0 {
				u.Input = string(r[:len(r)-1])
			}
		case "enter":
			mode := u.Mode
			u.Mode = ""
			switch mode {
			case "command":
				u.navigate(u.Input)
			case "filter":
				u.Filter = u.Input
				u.ensureSelection()
			case "patch", "create":
				u.Action = mode
				u.Mode = "confirm"
			}
		default:
			if len([]rune(k)) == 1 {
				u.Input += k
			}
		}
		return nil
	}
	switch k {
	case "q":
		u.Quit = true
	case "esc":
		if u.previousView != "" {
			u.showView(u.previousView)
			u.previousView = ""
		} else {
			u.Filter = ""
			u.ensureSelection()
		}
	case "1", "2", "3", "4", "5", "6":
		u.showView(dashboardViews[k[0]-'1'].key)
	case "tab":
		u.cycleView(1)
	case "shift+tab":
		u.cycleView(-1)
	case "g", "G":
		u.jumpToRow(k == "G")
	case ":":
		u.Mode = "command"
		u.Input = ""
	case "/":
		u.Mode = "filter"
		u.Input = u.Filter
	case "?":
		u.Mode = "help"
	case "j", "down":
		u.move(1)
	case "k", "up":
		u.move(-1)
	case "r":
		u.Notice = "Refresh requested"
	case "enter":
		if u.ViewName == "ctx" {
			if w := u.chosen(); w != nil {
				u.switchContext(str(w, "id"))
			}
		} else {
			u.Mode = "detail"
		}
	case "d", "y":
		u.Mode = "detail"
	case "a", "e", "c", "u", "ctrl+d", "R":
		if u.ViewName != "workers" && u.ViewName != "paused" {
			return nil
		}
		if len(u.M.C.members) > 0 {
			u.Notice = "Mesh inspection only. Use CLI cordon/uncordon or select a direct context."
			return nil
		}
		if u.Opt.ReadOnly || u.Busy {
			u.Notice = "Read-only or operation in progress"
			return nil
		}
		if k == "a" {
			u.Target = nil
			u.Mode = "create"
			u.Input = `{"url":"http://worker:8000","worker_type":"regular"}`
			return nil
		}
		w := u.chosen()
		if w == nil {
			return nil
		}
		u.Target = w
		if k == "e" {
			u.Mode = "patch"
			u.Input = `{"priority":50}`
			return nil
		}
		u.Action = map[string]string{"c": "cordon", "u": "uncordon", "ctrl+d": "delete", "R": "reconcile"}[k]
		u.Mode = "confirm"
		u.Input = ""
	}
	return nil
}
func (u *UI) render() string {
	var b strings.Builder
	w := max(1, u.Width)
	h := max(1, u.Height)
	line := strings.Repeat("─", max(0, w-2))
	base := safeText(u.M.C.Base)
	upstream := u.Snap.Upstream
	switch u.ViewName {
	case "loads":
		upstream = u.Snap.LoadUpstream
	case "models":
		upstream = u.Snap.ModelUpstream
	case "ctx":
		upstream = ""
	}
	if upstream != "" {
		base += " | Upstream: " + upstream
	}
	fmt.Fprintln(&b, fitCell(fmt.Sprintf(" SMGCTL  | Context: %s  | %s", fitCell(u.Context, max(1, w-22)), base), w))
	fmt.Fprintln(&b, fitCell(fmt.Sprintf(" %s  | Refresh %s | %s", cell(u.Snap.Loads, "version"), u.Opt.Interval, map[bool]string{true: "READ ONLY", false: "EXPERIMENTAL"}[u.Opt.ReadOnly || len(u.M.C.members) > 0]), w))
	if u.ViewName == "workers" {
		health, pressure, note := fleetSummary(u.Snap)
		fmt.Fprintln(&b, fitCell(" "+health+" | "+pressure, w))
		if note != "" {
			fmt.Fprintln(&b, fitCell(" "+note, w))
		}
	}
	if u.Snap.Err != nil {
		fmt.Fprintf(&b, " STALE: %s\n", truncate(u.Snap.Err.Error(), w-9))
	} else if u.Snap.At.IsZero() {
		b.WriteString(" Connecting…\n")
	} else {
		fmt.Fprintf(&b, " Snapshot %s | loads: %s\n", u.Snap.At.Format("15:04:05"), map[bool]string{true: "unavailable/stale", false: "cached"}[u.Snap.LoadErr != nil])
	}
	fmt.Fprintln(&b, u.tabs(w))
	fmt.Fprintln(&b, " "+fitCell(u.navigationHint(), w-1))
	rs := u.rows()
	fmt.Fprintf(&b, "┌%s┐\n", line)
	fmt.Fprintf(&b, " %s(%s)[%d] filter:%s\n", u.ViewName, safeText(u.Context), len(rs), safeText(u.Filter))
	columns := dashboardColumns(w)
	if u.ViewName == "workers" || u.ViewName == "paused" {
		if len(u.M.C.members) > 0 {
			columns = meshColumns(w)
		}
		fmt.Fprintln(&b, "  "+workerLine(columns, nil))
	}
	// Reserve the bottom border and prompt or status footer.
	visible := max(1, h-strings.Count(b.String(), "\n")-2)
	start := 0
	for i, r := range rs {
		if identity(r) == u.Selected && i >= visible {
			start = i - visible + 1
		}
	}
	for i := start; i < len(rs) && i < start+visible; i++ {
		r := rs[i]
		prefix := "  "
		if identity(r) == u.Selected {
			prefix = "> "
		}
		var row string
		switch u.ViewName {
		case "workers", "paused":
			row = workerLine(columns, r)
		case "pd":
			row = fmt.Sprintf("%-8s rank:%-3s %s%s", cell(r, "worker_type"), cell(r, "dp_rank"), memberPrefix(r), cell(r, "worker"))
		case "loads":
			row = fmt.Sprintf("%s rank:%s run:%s wait:%s KV:%s hit:%s", memberPrefix(r)+cell(r, "worker"), cell(r, "dp_rank"), cell(r, "num_running_reqs"), cell(r, "num_waiting_reqs"), ratio(r, "token_usage"), ratio(r, "cache_hit_rate"))
		default:
			row = memberPrefix(r) + cell(r, "id") + " " + cell(r, "url")
		}
		b.WriteString(prefix + fitCell(row, w-2) + "\n")
	}
	b.WriteString("└" + line + "┘\n")
	switch u.Mode {
	case "detail":
		v, _ := json.MarshalIndent(u.chosen(), "", "  ")
		return "DETAIL (Esc to return)\n" + string(v)
	case "help":
		return "SMGCTL HELP\n1–6 views | Tab / Shift+Tab cycle | Esc back\n:workers :loads :models :pd :maintenance :gateways :q\n/ filter | j/k or arrows | g/G first/last | Enter inspect/connect\nd/y describe JSON | a add | e patch | c cordon | u uncordon\nCtrl+D delete | R reconcile | r refresh | Esc return\nAll mutations require confirmation.\n"
	case "confirm":
		target := str(u.Target, "url")
		if u.Action == "create" || u.Action == "patch" {
			var spec Obj
			if err := json.Unmarshal([]byte(u.Input), &spec); err != nil {
				return "Invalid manifest. Press Esc to cancel."
			}
			if u.Action == "create" {
				target = str(spec, "url")
			}
			manifest, _ := json.MarshalIndent(spec, "", "  ")
			b.Reset()
			fmt.Fprintf(&b, " %s | %s\n%s\n", safeText(u.Context), safeText(u.M.C.Base), manifest)
		}
		fmt.Fprintf(&b, " Confirm %s %s? [y/N]\n", u.Action, safeText(target))
	case "command", "filter", "patch", "create":
		fmt.Fprintf(&b, " %s > %s\n", u.Mode, fitCell(u.Input, w-12))
	default:
		fmt.Fprintf(&b, " %s\n", fitCell(u.Notice, w-1))
	}
	return b.String()
}
