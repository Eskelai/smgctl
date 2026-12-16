package app

import (
	"context"
	"encoding/json"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	"io"
	"os"
	"strings"
	"time"
)

func decodeManifest(b []byte, o *Obj) error {
	if e := json.Unmarshal(b, o); e == nil {
		return nil
	}
	var raw Obj
	if e := yaml.Unmarshal(b, &raw); e != nil {
		return e
	}
	encoded, e := json.Marshal(raw)
	if e != nil {
		return e
	}
	return json.Unmarshal(encoded, o)
}
func outputYAML(w io.Writer, v any) error {
	enc := yaml.NewEncoder(w)
	defer enc.Close()
	enc.SetIndent(2)
	return enc.Encode(v)
}
func entrypoint(ctx context.Context, args []string) error {
	r := newRoot()
	r.SetArgs(args)
	return r.ExecuteContext(ctx)
}
func newRoot() *cobra.Command {
	r := &cobra.Command{Use: "smgctl", Short: "Manage Shepherd Model Gateway", SilenceUsage: true, SilenceErrors: true, Args: cobra.NoArgs}
	o := Options{Interval: 2 * time.Second}
	f := r.PersistentFlags()
	f.StringVar(&o.Context, "context", "", "Gateway context")
	f.StringVar(&o.Server, "server", "", "Override gateway URL")
	f.StringVar(&o.State, "state-dir", "", "Override local state directory")
	f.DurationVar(&o.Timeout, "timeout", 2*time.Minute, "Operation deadline")
	f.StringVar(&o.Theme, "theme", os.Getenv("SMGCTL_THEME"), "TUI theme (gruvbox, classic, mono)")
	f.BoolVar(&o.ReadOnly, "read-only", false, "Disable mutations")
	call := func(cmd *cobra.Command, args []string) error {
		if err := o.validate(); err != nil {
			return err
		}
		var path []string
		if cmd != r {
			path = strings.Fields(strings.TrimPrefix(cmd.CommandPath(), "smgctl "))
		}
		return runCommand(cmd.Context(), o, append(path, args...))
	}
	r.RunE = call
	add := func(parent *cobra.Command, use, short string, min, max int, aliases ...string) *cobra.Command {
		cmd := &cobra.Command{Use: use, Short: short, Aliases: aliases, Args: cobra.RangeArgs(min, max), RunE: call}
		parent.AddCommand(cmd)
		return cmd
	}
	get := add(r, "get RESOURCE", "List workers, loads or models", 1, 1)
	get.ValidArgs = []string{"workers", "worker", "wk", "loads", "models"}
	get.Flags().StringVarP(&o.Output, "output", "o", "", "Output format (json, yaml, wide)")
	get.Flags().BoolVar(&o.Watch, "watch", false, "Refresh continuously")
	get.Flags().DurationVar(&o.Interval, "interval", 2*time.Second, "Watch interval")
	get.Flags().StringVarP(&o.Selector, "selector", "l", "", "Worker label key=value")
	add(r, "describe worker NAME", "Inspect worker", 2, 2)
	create := add(r, "create", "Register worker from full spec", 0, 0)
	create.Flags().StringVarP(&o.File, "filename", "f", "", "Worker spec")
	_ = create.MarkFlagRequired("filename")
	add(r, "add worker URL", "Register worker from URL", 2, 2)
	for _, name := range []string{"patch", "replace"} {
		cmd := add(r, name+" worker NAME", "Update worker specification", 2, 2)
		cmd.Flags().StringVarP(&o.File, "filename", "f", "", "Specification file")
		_ = cmd.MarkFlagRequired("filename")
	}
	add(r, "edit worker NAME", "Edit partial fields in editor", 2, 2)
	del := add(r, "delete worker NAME", "Deregister worker", 2, 2)
	del.Flags().BoolVar(&o.Yes, "yes", false, "Confirm deletion")
	cordon := add(r, "cordon NAME", "Pause routing by deregistration", 1, 1, "pause")
	cordon.Flags().StringVar(&o.APIKeyEnv, "api-key-env", "", "Worker API key variable to resolve on uncordon")
	cordon.Flags().StringVar(&o.Spec, "spec", "", "Original authoritative registration specification")
	add(r, "uncordon NAME", "Restore paused worker", 1, 1, "resume")
	rec := add(r, "reconcile NAME", "Reconcile pause journal without remote mutations", 1, 1)
	rec.Flags().BoolVar(&o.ConfirmAbsent, "confirm-absent", false, "Confirm no registration job is pending")
	rec.Flags().BoolVar(&o.ConfirmPresent, "confirm-present", false, "Confirm visible worker configuration and identity")
	recover := add(r, "recover pending", "Inspect ambiguous mutation", 1, 1)
	recover.Flags().BoolVar(&o.Confirm, "confirm", false, "Acknowledge checked pending mutation")
	inv := &cobra.Command{Use: "inventory", Short: "Authoritative worker specifications"}
	r.AddCommand(inv)
	im := add(inv, "import", "Import full worker spec", 0, 0)
	im.Flags().StringVarP(&o.File, "filename", "f", "", "Worker specification")
	_ = im.MarkFlagRequired("filename")
	cfg := &cobra.Command{Use: "config", Short: "Gateway contexts"}
	r.AddCommand(cfg)
	add(cfg, "get-contexts", "List contexts", 0, 0)
	add(cfg, "current-context", "Show active context", 0, 0)
	add(cfg, "use-context NAME", "Switch active context", 1, 1)
	set := add(cfg, "set-context NAME", "Create or update context", 1, 1)
	set.Flags().StringSliceVar(&o.Members, "members", nil, "Comma-separated direct gateway context names")
	set.Flags().StringVar(&o.AuthScope, "auth-scope", "auto", "Bearer credential scope (auto, all)")
	set.Flags().StringVar(&o.TokenEnv, "token-env", "", "Credential environment variable")
	set.Flags().StringVar(&o.Username, "username", "", "HTTP Basic username")
	set.Flags().StringVar(&o.PasswordEnv, "password-env", "", "HTTP Basic password environment variable")
	set.Flags().StringVar(&o.CA, "ca-file", "", "CA certificate file")
	cache := &cobra.Command{Use: "cache", Short: "Cache operations"}
	r.AddCommand(cache)
	flush := add(cache, "flush", "Flush fleet cache", 0, 0)
	flush.Flags().BoolVar(&o.All, "all", false, "All workers")
	flush.Flags().BoolVar(&o.Yes, "yes", false, "Confirm fleet-wide operation")
	tui := add(r, "tui", "Interactive worker management", 0, 0)
	tui.Flags().DurationVar(&o.Interval, "interval", 2*time.Second, "Refresh interval")
	add(r, "version", "Print client version", 0, 0)
	return r
}
