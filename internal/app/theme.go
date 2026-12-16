package app

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type tuiTheme struct {
	body, title, selected, warning, failure, header, border lipgloss.Style
	ready, draining, paused                                 lipgloss.Style
}

func themeFor(name string) (tuiTheme, error) {
	base := lipgloss.NewStyle()
	switch name {
	case "", "gruvbox":
		base = base.Background(lipgloss.Color("#282828"))
		body := base.Foreground(lipgloss.Color("#ebdbb2"))
		return tuiTheme{
			body:     body,
			title:    body.Bold(true).Foreground(lipgloss.Color("#fabd2f")),
			selected: body.Bold(true).Background(lipgloss.Color("#504945")),
			warning:  body.Bold(true).Foreground(lipgloss.Color("#fabd2f")),
			failure:  body.Bold(true).Foreground(lipgloss.Color("#ff9a88")),
			header:   body.Foreground(lipgloss.Color("#8ec07c")),
			border:   body.Foreground(lipgloss.Color("#a89984")),
			ready:    body.Foreground(lipgloss.Color("#b8bb26")),
			draining: body.Foreground(lipgloss.Color("#fdab64")),
			paused:   body.Foreground(lipgloss.Color("#a9c5b9")),
		}, nil
	case "classic":
		return tuiTheme{
			body:     base,
			title:    base.Bold(true).Foreground(lipgloss.Color("79")),
			selected: base.Bold(true).Background(lipgloss.Color("236")).Foreground(lipgloss.Color("231")),
			warning:  base.Bold(true).Foreground(lipgloss.Color("221")),
			failure:  base.Bold(true).Foreground(lipgloss.Color("210")),
			header:   base.Foreground(lipgloss.Color("81")),
			border:   base,
			ready:    base.Foreground(lipgloss.Color("114")),
			draining: base.Foreground(lipgloss.Color("215")),
			paused:   base.Foreground(lipgloss.Color("117")),
		}, nil
	case "mono":
		return tuiTheme{}, nil
	default:
		return tuiTheme{}, fmt.Errorf("unknown theme %q (choose gruvbox, classic or mono)", name)
	}
}

func dashboardStatus(worker Obj) string {
	phase := status(worker)
	if strings.EqualFold(phase, "ready") {
		if worker["is_healthy"] == false || worker["stalled"] == true {
			return "Degraded"
		}
		if members, ok := worker["members"].(map[string]Obj); ok {
			for _, member := range members {
				if dashboardStatus(member) == "Degraded" {
					return "Degraded"
				}
			}
		}
	}
	return phase
}

func (theme tuiTheme) healthStyle(text string) lipgloss.Style {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "ready":
		return theme.ready
	case "cordoning", "draining", "resuming":
		return theme.draining
	case "paused":
		return theme.paused
	case "conflict", "degraded", "diverged", "error", "failed", "unhealthy", "offline":
		return theme.failure
	case "pending", "stale":
		return theme.warning
	default:
		return theme.body
	}
}

func (theme tuiTheme) renderWorkerRow(line string, columns []workerColumn) string {
	if len(columns) < 2 {
		return theme.body.Render(line)
	}
	start := 2 + columns[0].width + 2
	end := min(start+columns[1].width, ansi.StringWidth(line))
	style := theme.body
	if strings.HasPrefix(line, "> ") {
		style = theme.selected
	}
	if end <= start {
		return style.Render(line)
	}
	health := ansi.Cut(line, start, end)
	healthStyle := style.Foreground(theme.healthStyle(health).GetForeground())
	return style.Render(ansi.Cut(line, 0, start)) + healthStyle.Render(health) + style.Render(ansi.Cut(line, end, ansi.StringWidth(line)))
}

func (theme tuiTheme) configureEditor(editor *textarea.Model) {
	style := textarea.Style{
		Base: theme.body, Text: theme.body,
		CursorLine:       theme.selected,
		CursorLineNumber: theme.title,
		LineNumber:       theme.border, EndOfBuffer: theme.border,
		Placeholder: theme.header, Prompt: theme.header,
	}
	editor.FocusedStyle, editor.BlurredStyle = style, style
	editor.Cursor.Style = theme.title
	editor.Cursor.TextStyle = theme.body
}
