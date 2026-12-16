package app

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestThemeHealthAndSelection(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })
	colorSGR := regexp.MustCompile("\\x1b\\[(?:[0-9]+;)*(?:3[0-9]|4[0-9]|9[0-7]|10[0-7])(?:;|m)")
	for _, name := range []string{"gruvbox", "classic", "mono"} {
		t.Run(name, func(t *testing.T) {
			theme, err := themeFor(name)
			if err != nil {
				t.Fatal(err)
			}
			u := newUI(context.Background(), Config{}, Manager{}, "theme-check", Options{})
			ready := Obj{"id": "a", "url": "http://a", "status": "ready"}
			degraded := Obj{"id": "b", "url": "http://b", "status": "ready", "is_healthy": false}
			u.Snap = Snapshot{Workers: []Obj{ready, degraded, {"id": "c", "url": "http://c", "status": "draining"}, {"id": "d", "url": "http://d", "status": "paused", "local_phase": "Paused"}}, At: time.Now()}
			u.Selected = "b"
			u.Notice = "WARNING: Check gateway credentials"
			editor := textarea.New()
			theme.configureEditor(&editor)
			editor.SetWidth(75)
			editor.SetValue("{\"priority\": 50}")
			editor.Focus()
			ui := teaUI{u: u, theme: theme, editor: editor}
			assertView := func(expected ...string) {
				t.Helper()
				styled := ui.View()
				plain := ansi.Strip(styled)
				for _, word := range expected {
					if !strings.Contains(plain, word) {
						t.Fatalf("missing %q in %s", word, plain)
					}
				}
				if colorSGR.MatchString(styled) != (name != "mono") {
					t.Fatalf("unexpected color in %s rendering", name)
				}
			}
			assertView("> b", "Degraded", "ready", "draining", "Paused", "WARNING:")
			if name != "mono" {
				maxWidth := 12
				warning := theme.selected.Foreground(theme.failure.GetForeground()).Render("Degraded" + strings.Repeat(" ", maxWidth-len("Degraded")))
				if !strings.Contains(ui.View(), warning) {
					t.Fatal("selected worker lost its degraded health color")
				}
			}
			u.Snap.Err = errors.New("gateway unavailable")
			assertView("STALE: gateway unavailable", "> b", "Degraded")
			u.Snap.Err = nil
			u.Mode = "detail"
			assertView("DETAIL", "\"is_healthy\": false")
			u.Mode, u.Target = "patch", degraded
			ui.formErr = "priority must be a number"
			assertView("Patch b", "Ctrl+S review", "Error: priority must be a number")
			u.Mode, u.Action = "confirm", "cordon"
			assertView("Confirm cordon http://b? [y/N]")
		})
	}
}

func TestDashboardStatusUsesObservedHealth(t *testing.T) {
	cases := []struct {
		worker Obj
		want   string
	}{
		{Obj{"status": "ready"}, "ready"},
		{Obj{"status": "ready", "is_healthy": false}, "Degraded"},
		{Obj{"status": "ready", "stalled": true}, "Degraded"},
		{Obj{"status": "draining", "is_healthy": false}, "draining"},
		{Obj{"status": "ready", "local_phase": "Paused", "is_healthy": false}, "Paused"},
		{Obj{"status": "ready", "members": map[string]Obj{"a": {"status": "ready", "is_healthy": true}, "b": {"status": "ready", "is_healthy": false}}}, "Degraded"},
	}
	for _, c := range cases {
		if got := dashboardStatus(c.worker); got != c.want {
			t.Errorf("%v: got %q; want %q", c.worker, got, c.want)
		}
	}
}
