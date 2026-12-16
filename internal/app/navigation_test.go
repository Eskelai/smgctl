package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
)

func TestDashboardNavigation(t *testing.T) {
	u := newUI(context.Background(), Config{}, Manager{}, "lab", Options{})
	u.apply(Snapshot{Workers: []Obj{
		{"id": "a", "url": "http://a:8000"},
		{"id": "b", "url": "http://b:8000"},
	}, At: time.Now()})
	u.key("G")
	if u.Selected != "b" {
		t.Fatal("G did not select the last worker")
	}
	u.key("g")
	if u.Selected != "a" {
		t.Fatal("g did not select the first worker")
	}
	u.key("G")
	u.key("2")
	u.key("tab")
	if u.ViewName != "models" || !strings.Contains(u.render(), "[3 Models]") {
		t.Fatal(u.render())
	}
	u.key("shift+tab")
	if u.ViewName != "loads" {
		t.Fatal(u.ViewName)
	}
	u.key("1")
	if u.ViewName != "workers" || u.Selected != "b" {
		t.Fatal(u.ViewName, u.Selected)
	}
	u.key("esc")
	if u.ViewName != "loads" {
		t.Fatal(u.ViewName)
	}
	u.key("1")
	u.key("/")
	u.key("2")
	u.key("tab")
	if u.ViewName != "workers" || u.Input != "2" {
		t.Fatal("navigation intercepted filter text")
	}
	u.key("esc")
	u.key("c")
	u.key("6")
	if u.Mode != "confirm" || u.ViewName != "workers" || str(u.Target, "id") != "b" {
		t.Fatal("navigation interrupted confirmation")
	}
	u.key("esc")
	tui := &teaUI{u: u, editor: textarea.New()}
	tui.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	tui.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("4")})
	if u.Mode != "patch" || u.ViewName != "workers" || !strings.Contains(tui.editor.Value(), "4") {
		t.Fatal("navigation intercepted manifest input")
	}
	tui.Update(tea.KeyMsg{Type: tea.KeyEsc})
	u.navigate("maintenance")
	if u.ViewName != "paused" {
		t.Fatal(u.ViewName)
	}
	u.navigate("gateways")
	if u.ViewName != "ctx" {
		t.Fatal(u.ViewName)
	}
}
