package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestDashboardResize(t *testing.T) {
	u := newUI(context.Background(), Config{}, Manager{C: Client{Base: "https://" + strings.Repeat("gateway.", 14) + "example"}}, "production", Options{})
	workers := make([]Obj, 0, 45)
	for i := range 44 {
		workers = append(workers, Obj{"id": fmt.Sprint(i), "url": fmt.Sprintf("http://worker-%02d", i), "status": "ready"})
	}
	workers = append(workers, Obj{"id": "selected", "url": "https://workers.example.test/through/the/shared/proxy/worker-99", "status": "ready", "worker_type": "regular"})
	u.apply(Snapshot{Workers: workers, At: time.Now()})
	u.Selected = "selected"
	u.Notice = "Footer stays visible"
	for _, size := range [][2]int{{80, 24}, {160, 45}, {80, 24}} {
		u.Width, u.Height = size[0], size[1]
		view := u.render()
		lines := strings.Split(strings.TrimSuffix(view, "\n"), "\n")
		if len(lines) > u.Height {
			t.Fatalf("height %d > %d", len(lines), u.Height)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > u.Width {
				t.Fatalf("line exceeds width %d: %s", u.Width, line)
			}
		}
		if !strings.Contains(view, "Context: production") || !strings.Contains(lines[len(lines)-1], u.Notice) || u.Selected != "selected" {
			t.Fatalf("context, footer or selection lost:\n%s", view)
		}
		if !strings.Contains(view, "> …") || !strings.Contains(view, "/worker-99") || !strings.Contains(view, "ready") {
			t.Fatalf("selected worker identity or status missing:\n%s", view)
		}
		if strings.Contains(view, "RANKS") != (u.Width >= 100) || strings.Contains(view, "   URL") != (u.Width >= 120) {
			t.Fatalf("unexpected columns for width %d:\n%s", u.Width, view)
		}
	}
}
