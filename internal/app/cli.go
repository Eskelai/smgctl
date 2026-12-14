package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime/debug"
	"sort"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"
)

type Options struct {
	Members                                                            []string
	AuthScope, APIKeyEnv                                               string
	Username, PasswordEnv, Theme                                       string
	Context, Server, State, Output, File, Spec, Selector, TokenEnv, CA string
	Timeout, Interval                                                  time.Duration
	Watch, Yes, ReadOnly, ConfirmAbsent, ConfirmPresent, Confirm, All  bool
}

func (o Options) validate() error {
	if o.Timeout <= 0 || o.Interval <= 0 {
		return errors.New("invalid duration")
	}
	if o.Output != "" && o.Output != "json" && o.Output != "wide" && o.Output != "yaml" {
		return errors.New("output must be json, yaml or wide")
	}
	if o.Selector != "" {
		k, _, ok := strings.Cut(o.Selector, "=")
		if !ok || k == "" {
			return errors.New("selector must be key=value")
		}
	}
	if o.ConfirmAbsent && o.ConfirmPresent {
		return errors.New("conflicting recovery confirmations")
	}
	return nil
}
func workerResource(s string) bool { return s == "worker" || s == "workers" || s == "wk" }
func outputJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r >= 128 && r <= 159 {
			return ' '
		}
		return r
	}, s)
}
func cell(o Obj, k string) string {
	v, ok := o[k]
	if !ok || v == nil {
		return "-"
	}
	return safeText(fmt.Sprint(v))
}
func workerModels(worker Obj) string {
	if id := str(worker, "model_id"); id != "" {
		return safeText(id)
	}
	models, _ := worker["models"].([]any)
	var names []string
	for _, model := range models {
		card, _ := model.(Obj)
		if id := str(card, "id"); id != "" {
			names = append(names, safeText(id))
		}
	}
	if len(names) == 0 {
		return "-"
	}
	return strings.Join(names, ", ")
}

func status(w Obj) string {
	if x := str(w, "local_phase"); x != "" {
		return x
	}
	return cell(w, "status")
}
func printRows(w io.Writer, ws []Obj, wide bool) {
	t := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	mesh := len(ws) > 0 && ws[0]["members"] != nil
	if mesh {
		fmt.Fprint(t, "NAME\tSTATUS\tWORKER TYPE\tMEMBERS")
	} else {
		fmt.Fprint(t, "NAME\tSTATUS\tWORKER TYPE\tRANKS\tMODEL\tINFLIGHT")
	}
	if wide {
		fmt.Fprint(t, "\tURL\tID")
	}
	fmt.Fprintln(t)
	for _, v := range ws {
		fmt.Fprintf(t, "%s\t%s\t%s", safeText(name(v)), safeText(status(v)), safeText(workerType(v)))
		if mesh {
			fmt.Fprintf(t, "\t%s", cell(v, "membership"))
		} else {
			fmt.Fprintf(t, "\t%s\t%s\t%s", rankDisplay(v), workerModels(v), cell(v, "load"))
		}
		if wide {
			fmt.Fprintf(t, "\t%s\t%s", cell(v, "url"), workerIDs(v))
		}
		fmt.Fprintln(t)
	}
	t.Flush()
}
func filtered(ws []Obj, selector string) []Obj {
	out := make([]Obj, 0, len(ws))
	for _, w := range ws {
		if selector != "" {
			k, v, _ := strings.Cut(selector, "=")
			l, _ := w["labels"].(map[string]any)
			if str(l, k) != v {
				continue
			}
		}
		out = append(out, w)
	}
	sort.SliceStable(out, func(i, j int) bool { return name(out[i]) < name(out[j]) })
	return out
}
func loadRows(o Obj) []Obj {
	var rows []Obj
	if ls, ok := o["loads"].([]any); ok {
		for _, v := range ls {
			if w, ok := v.(map[string]any); ok {
				rows = append(rows, w)
			}
		}
	}
	return rows
}
func ratio(w Obj, k string) string {
	if n, ok := w[k].(float64); ok {
		return fmt.Sprintf("%.1f%%", n*100)
	}
	return "-"
}
func printLoads(w io.Writer, o Obj) {
	t := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "Gateway snapshot: %s (%s; cached engine reports)\n", cell(o, "timestamp"), cell(o, "version"))
	fmt.Fprintln(t, "WORKER\tRANK\tRUN\tWAIT\tKV\tHIT\tTOK/S")
	for _, v := range loadRows(o) {
		fmt.Fprintf(t, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", memberPrefix(v)+cell(v, "worker"), cell(v, "dp_rank"), cell(v, "num_running_reqs"), cell(v, "num_waiting_reqs"), ratio(v, "token_usage"), ratio(v, "cache_hit_rate"), cell(v, "gen_throughput"))
	}
	t.Flush()
}
func configCommand(o Options, a []string) error {
	if len(a) < 2 {
		return errors.New("config subcommand required")
	}
	switch a[1] {
	case "get-contexts", "current-context":
		if len(a) != 2 {
			return errors.New("unexpected argument")
		}
		c, e := loadConfig()
		if e != nil {
			return e
		}
		if a[1] == "current-context" {
			fmt.Println(c.Current)
			return nil
		}
		keys := []string{}
		for k := range c.Contexts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			p := " "
			if k == c.Current {
				p = "*"
			}
			fmt.Printf("%s %-20s %s\n", p, safeText(k), safeText(c.Contexts[k].display()))
		}
		return nil
	case "set-context":
		if len(a) != 3 || a[2] == "" {
			return errors.New("context name required")
		}
		gateway := Gateway{Members: o.Members}
		if len(o.Members) > 0 {
			if o.Server != "" || o.TokenEnv != "" || o.PasswordEnv != "" || o.Username != "" || o.CA != "" || o.AuthScope == "all" {
				return errors.New("configure servers and credentials on individual mesh members")
			}
		} else {
			server, err := normalizeServer(o.Server)
			if err != nil {
				return err
			}
			gateway = Gateway{Server: server, TokenEnv: o.TokenEnv, CA: o.CA, Username: o.Username, PasswordEnv: o.PasswordEnv, AuthScope: o.AuthScope}
			if err := gateway.validateAuth(); err != nil {
				return err
			}
		}
		return mutateConfig(func(c *Config) error {
			c.Contexts[a[2]] = gateway
			for key, g := range c.Contexts {
				if len(g.Members) > 0 {
					if err := c.validateMesh(key); err != nil {
						return err
					}
				}
			}
			if c.Current == "" {
				c.Current = a[2]
			}
			return nil
		})
	case "use-context":
		if len(a) != 3 {
			return errors.New("config use-context NAME")
		}
		return mutateConfig(func(c *Config) error {
			if _, ok := c.Contexts[a[2]]; !ok {
				return errors.New("unknown context")
			}
			c.Current = a[2]
			return nil
		})
	}
	return errors.New("unknown config command")
}
func editFile(ctx context.Context, m Manager, key string) error {
	ws, e := m.C.list(ctx, "")
	if e != nil {
		return e
	}
	w, e := resolve(ws, key)
	if e != nil {
		return e
	}
	id := str(w, "id")
	live, e := m.C.get(ctx, id)
	if e != nil {
		return e
	}
	p := Obj{}
	for _, k := range []string{"priority", "cost", "labels", "health"} {
		if v, ok := live[k]; ok && v != nil {
			p[k] = v
		}
	}
	if l, ok := p["labels"].(map[string]any); ok {
		for k := range l {
			if strings.HasPrefix(k, "smg.ai/discovery-") {
				delete(l, k)
			}
		}
	}
	f, e := os.CreateTemp("", "smgctl-edit-*.json")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = outputJSON(f, p)
	f.Close()
	if e != nil {
		return e
	}
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	args := strings.Fields(editor)
	if len(args) == 0 {
		return errors.New("invalid editor")
	}
	cmd := exec.CommandContext(ctx, args[0], append(args[1:], f.Name())...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		return e
	}
	next, e := readSpec(f.Name())
	if e != nil {
		return e
	}
	patch := Obj{}
	for k, v := range next {
		if old, ok := p[k].(map[string]any); ok {
			if nn, ok := v.(map[string]any); ok {
				for key := range old {
					if _, ok := nn[key]; !ok {
						return errors.New("PATCH cannot remove nested fields; use full replace")
					}
				}
			}
		}
		if !subset(v, p[k]) {
			patch[k] = v
		}
	}
	for k := range p {
		if _, ok := next[k]; !ok {
			return errors.New("PATCH cannot remove fields; use full replace")
		}
	}
	if len(patch) == 0 {
		return nil
	}
	return m.edit(ctx, id, "PATCH", patch)
}

// Release builds set version from the Git tag. go install embeds the module version.
var version string

func clientVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

func runCommand(root context.Context, o Options, a []string) error {
	if len(a) == 1 && a[0] == "version" {
		fmt.Println("smgctl", clientVersion())
		return nil
	}
	if len(a) > 0 && a[0] == "config" {
		if o.ReadOnly && len(a) > 1 && (a[1] == "set-context" || a[1] == "use-context") {
			return errors.New("read-only mode")
		}
		return configCommand(o, a)
	}
	c, e := loadConfig()
	if e != nil {
		return e
	}
	m, n, e := managerFor(c, o.Context, o.Server, o.State, 15*time.Second)
	if e != nil {
		return e
	}
	if len(a) == 0 || len(a) == 1 && a[0] == "tui" {
		return launchTUI(root, c, m, n, o)
	}
	if o.ReadOnly && a[0] != "get" && a[0] != "describe" {
		return errors.New("read-only mode")
	}
	if len(m.C.members) > 0 {
		switch a[0] {
		case "get", "describe", "cordon", "uncordon":
		default:
			return errors.New("select an individual member for this operation")
		}
	}
	ctx, cancel := context.WithTimeout(root, o.Timeout)
	defer cancel()
	switch a[0] {
	case "get":
		if len(a) != 2 {
			return errors.New("get workers|loads|models")
		}
		for {
			fetch, stop := context.WithTimeout(root, o.Timeout)
			var err error
			var upstream string
			m.C.upstream = &upstream
			switch {
			case workerResource(a[1]):
				var ws []Obj
				ws, err = m.rows(fetch)
				if err == nil {
					ws = filtered(ws, o.Selector)
					if o.Output == "yaml" {
						err = outputYAML(os.Stdout, Obj{"items": ws})
					} else if o.Output == "json" {
						err = outputJSON(os.Stdout, Obj{"items": ws})
					} else {
						printRows(os.Stdout, ws, o.Output == "wide")
					}
				}
			case a[1] == "loads":
				var v Obj
				v, err = m.loads(fetch)
				if err == nil {
					if o.Output == "yaml" {
						err = outputYAML(os.Stdout, v)
					} else if o.Output == "json" {
						err = outputJSON(os.Stdout, v)
					} else {
						printLoads(os.Stdout, v)
					}
				}
			case a[1] == "models":
				var v Obj
				v, err = m.models(fetch)
				if err == nil {
					err = outputJSON(os.Stdout, v)
				}
			default:
				err = errors.New("unknown resource")
			}
			stop()
			if upstream != "" {
				fmt.Fprintln(os.Stderr, "Upstream:", upstream)
			}
			if err != nil {
				return err
			}
			if !o.Watch {
				return nil
			}
			select {
			case <-root.Done():
				return nil
			case <-time.After(o.Interval):
			}
		}
	case "describe":
		if len(a) != 3 || !workerResource(a[1]) {
			return errors.New("describe worker NAME")
		}
		var upstream string
		m.C.upstream = &upstream
		ws, e := m.rows(ctx)
		if upstream != "" {
			fmt.Fprintln(os.Stderr, "Upstream:", upstream)
		}
		if e != nil {
			return e
		}
		w, e := resolve(ws, a[2])
		if e != nil {
			return e
		}
		return outputJSON(os.Stdout, w)
	case "inventory":
		if len(a) != 2 || a[1] != "import" || o.File == "" {
			return errors.New("inventory import -f SPEC.json")
		}
		p, e := readSpec(o.File)
		if e != nil {
			return e
		}
		return m.importSpec(ctx, p)
	case "create", "add":
		var p Obj
		if a[0] == "add" && len(a) == 3 && workerResource(a[1]) {
			p = Obj{"url": a[2]}
		} else if a[0] == "create" && len(a) == 1 && o.File != "" {
			p, e = readSpec(o.File)
			if e != nil {
				return e
			}
		} else {
			return errors.New("create -f SPEC.json")
		}
		id, e := m.create(ctx, p)
		if e == nil {
			fmt.Println(id, "ready")
		}
		return e
	case "delete":
		if len(a) != 3 || !workerResource(a[1]) || !o.Yes {
			return errors.New("delete worker NAME --yes")
		}
		return m.delete(ctx, a[2])
	case "patch", "replace":
		if len(a) != 3 || !workerResource(a[1]) || o.File == "" {
			return errors.New("patch|replace worker NAME -f FILE")
		}
		p, e := readSpec(o.File)
		if e != nil {
			return e
		}
		method := "PATCH"
		if a[0] == "replace" {
			method = "PUT"
		}
		return m.edit(ctx, a[2], method, p)
	case "edit":
		if len(a) != 3 || !workerResource(a[1]) {
			return errors.New("edit worker NAME")
		}
		return editFile(ctx, m, a[2])
	case "cordon", "pause", "uncordon", "resume", "reconcile":
		if len(a) != 2 {
			return errors.New("worker name or ID required")
		}
		if a[0] == "reconcile" {
			return m.reconcile(ctx, a[1], o.ConfirmAbsent, o.ConfirmPresent)
		}
		if a[0] == "cordon" || a[0] == "pause" {
			var p Obj
			if o.Spec != "" {
				p, e = readSpec(o.Spec)
				if e != nil {
					return e
				}
			}
			e = m.maintenance(ctx, "cordon", a[1], p, o.APIKeyEnv)
		} else {
			e = m.maintenance(ctx, "uncordon", a[1], nil, "")
		}
		if e == nil {
			fmt.Printf("worker/%s %s completed\n", a[1], a[0])
		}
		return e
	case "recover":
		if len(a) != 2 || a[1] != "pending" {
			return errors.New("recover pending [--confirm]")
		}
		return m.recoverPending(ctx, o.Confirm)
	case "cache":
		if len(a) != 2 || a[1] != "flush" || !o.All || !o.Yes {
			return errors.New("cache flush --all --yes")
		}
		return m.flush(ctx)
	}
	return errors.New("unknown command; use --help")
}
func Main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if e := entrypoint(ctx, os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, safeText(e.Error()))
		os.Exit(1)
	}
}
func truncate(s string, n int) string {
	r := []rune(safeText(s))
	if n < 1 {
		return ""
	}
	if len(r) > n {
		return string(r[:n-1]) + ":"
	}
	return string(r)
}
