package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type teaUI struct {
	u       *UI
	theme   tuiTheme
	editor  textarea.Model
	formErr string
}
type tickMsg time.Time

func (t teaUI) fetch() tea.Cmd {
	if f := t.u.fetch(); f != nil {
		return func() tea.Msg { return f() }
	}
	return nil
}
func (t teaUI) tick() tea.Cmd {
	return tea.Tick(t.u.Opt.Interval, func(now time.Time) tea.Msg { return tickMsg(now) })
}
func (t *teaUI) Init() tea.Cmd { return tea.Batch(t.fetch(), t.tick()) }
func (t *teaUI) editing() bool { return t.u.Mode == "create" || t.u.Mode == "patch" }

func (t *teaUI) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		t.u.Width = v.Width
		t.u.Height = v.Height
		t.editor.SetWidth(max(1, v.Width-4))
		t.editor.SetHeight(max(1, min(8, v.Height-4)))
	case tea.KeyMsg:
		k := v.String()
		if t.editing() {
			switch k {
			case "ctrl+s":
				var spec Obj
				err := decodeManifest([]byte(t.editor.Value()), &spec)
				if err == nil && t.u.Mode == "patch" {
					err = validatePatch(spec)
				} else if err == nil {
					err = validateSpec(spec)
				}
				if err != nil {
					t.formErr = err.Error()
					return t, nil
				}
				encoded, err := json.Marshal(spec)
				if err != nil {
					t.formErr = err.Error()
					return t, nil
				}
				t.u.Input = string(encoded)
				k = "enter"
			case "esc", "ctrl+c":
			default:
				t.formErr = ""
				var cmd tea.Cmd
				t.editor, cmd = t.editor.Update(msg)
				return t, cmd
			}
		} else if (t.u.Mode == "command" || t.u.Mode == "filter") && v.Type == tea.KeyRunes {
			t.u.Input += string(v.Runes)
			return t, nil
		} else if t.u.Mode == "" && v.Type == tea.KeyRunes && !v.Paste && len(v.Runes) > 1 {
			switch v.Runes[0] {
			case ':', '/':
				t.u.key(string(v.Runes[0]))
				t.u.Input += string(v.Runes[1:])
			}
			return t, nil
		}
		gen := t.u.Generation
		f := t.u.key(k)
		if t.editing() {
			t.formErr = ""
			t.editor.SetValue(t.u.Input)
			t.editor.CursorEnd()
			return t, t.editor.Focus()
		}
		t.editor.Blur()
		if t.u.Quit {
			return t, tea.Quit
		}
		if f != nil {
			return t, func() tea.Msg { return f() }
		}
		if k == "r" || gen != t.u.Generation {
			return t, t.fetch()
		}
	case Snapshot:
		t.u.apply(v)
	case Result:
		t.u.done(v)
		return t, t.fetch()
	case tickMsg:
		return t, tea.Batch(t.fetch(), t.tick())
	default:
		if t.editing() {
			var cmd tea.Cmd
			t.editor, cmd = t.editor.Update(msg)
			return t, cmd
		}
	}
	return t, nil
}

type tuiTheme struct {
	body, title, selected, warning, failure, header, border lipgloss.Style
}

func themeFor(name string) (tuiTheme, error) {
	var theme tuiTheme
	switch name {
	case "", "gruvbox":
		base := lipgloss.NewStyle().Background(lipgloss.Color("#282828"))
		theme.body = base.Foreground(lipgloss.Color("#ebdbb2"))
		theme.title = base.Bold(true).Foreground(lipgloss.Color("#fabd2f"))
		theme.selected = base.Bold(true).Foreground(lipgloss.Color("#b8bb26")).Background(lipgloss.Color("#504945"))
		theme.warning = base.Bold(true).Foreground(lipgloss.Color("#fe8019"))
		theme.failure = base.Foreground(lipgloss.Color("#fb4934"))
		theme.header = base.Foreground(lipgloss.Color("#8ec07c"))
		theme.border = base.Foreground(lipgloss.Color("#a89984"))
	case "classic":
		theme.title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("79"))
		theme.selected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("81"))
		theme.warning = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("221"))
		theme.failure = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	default:
		return theme, fmt.Errorf("unknown theme %q (choose gruvbox or classic)", name)
	}
	return theme, nil
}

func (t *teaUI) View() string {
	theme := t.theme
	if t.editing() {
		label := "Register worker"
		if t.u.Mode == "patch" {
			label = "Patch " + safeText(name(t.u.Target))
		}
		view := theme.title.Render(label) + "\n" + t.editor.View() + "\nJSON or YAML · Ctrl+S review · Esc cancel"
		if t.formErr != "" {
			view += "\n" + theme.failure.Render(safeText(t.formErr))
		}
		return view
	}
	content := strings.TrimSuffix(t.u.render(), "\n")
	switch t.u.Mode {
	case "detail", "help", "confirm":
		content = ansi.Hardwrap(content, max(1, t.u.Width), true)
	}
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		line = fitCell(line, t.u.Width)
		style := theme.body
		switch {
		case i == 0:
			style = theme.title
		case strings.HasPrefix(line, "> "):
			style = theme.selected
		case strings.HasPrefix(line, " Confirm "):
			style = theme.warning
		case strings.HasPrefix(line, " STALE:") || strings.HasPrefix(line, " Error:"):
			style = theme.failure
		case strings.HasPrefix(line, "┌") || strings.HasPrefix(line, "└"):
			style = theme.border
		case strings.HasPrefix(line, "  NAME") || strings.Contains(line, "] filter:"):
			style = theme.header
		}
		if t.u.Mode != "detail" && t.u.Mode != "help" && line == t.u.tabs(t.u.Width) {
			start := strings.IndexByte(line, '[')
			end := strings.IndexByte(line, ']')
			if start >= 0 && end > start {
				lines[i] = theme.header.Render(line[:start]) + theme.selected.Render(line[start:end+1]) + theme.header.Render(line[end+1:])
				continue
			}
		}
		lines[i] = style.Render(line)
	}
	return theme.body.Width(t.u.Width).Height(t.u.Height).Render(strings.Join(lines, "\n"))
}
func launchTUI(root context.Context, c Config, m Manager, n string, o Options) error {
	theme, err := themeFor(o.Theme)
	if err != nil {
		return err
	}
	editor := textarea.New()
	if o.Theme != "classic" {
		editor.FocusedStyle.Base = theme.body
		editor.FocusedStyle.Text = theme.body
		editor.FocusedStyle.CursorLine = theme.selected
		editor.FocusedStyle.LineNumber = theme.border
		editor.FocusedStyle.CursorLineNumber = theme.title
		editor.FocusedStyle.Prompt = theme.header
	}
	editor.CharLimit = 64 * 1024
	editor.SetHeight(8)
	editor.SetWidth(96)
	p := tea.NewProgram(&teaUI{theme: theme, u: newUI(root, c, m, n, o), editor: editor}, tea.WithAltScreen(), tea.WithContext(root))
	_, e := p.Run()
	if e != nil {
		return fmt.Errorf("TUI: %w", e)
	}
	return nil
}
