package app

import (
	"fmt"
	"strings"
)

var dashboardViews = []struct{ key, title, compact string }{
	{"workers", "Workers", "Work"},
	{"loads", "Loads", "Load"},
	{"models", "Models", "Model"},
	{"pd", "PD", "PD"},
	{"paused", "Maintenance", "Maint"},
	{"ctx", "Gateways", "Gates"},
}

type viewPosition struct {
	filter   string
	selected string
}

func (u *UI) showView(view string) {
	if view == u.ViewName {
		return
	}
	if u.viewPositions == nil {
		u.viewPositions = make(map[string]viewPosition)
	}
	u.viewPositions[u.ViewName] = viewPosition{u.Filter, u.Selected}
	u.previousView, u.ViewName = u.ViewName, view
	position := u.viewPositions[view]
	u.Filter, u.Selected = position.filter, position.selected
	u.ensureSelection()
}

func (u *UI) cycleView(direction int) {
	for i, view := range dashboardViews {
		if view.key == u.ViewName {
			u.showView(dashboardViews[(i+direction+len(dashboardViews))%len(dashboardViews)].key)
			return
		}
	}
}

func (u *UI) jumpToRow(last bool) {
	rows := u.rows()
	if len(rows) == 0 {
		return
	}
	index := 0
	if last {
		index = len(rows) - 1
	}
	u.Selected = identity(rows[index])
}

func (u *UI) tabs(width int) string {
	var tabs []string
	var active string
	for i, view := range dashboardViews {
		title := view.title
		if width < 72 {
			title = view.compact
		}
		label := fmt.Sprintf("%d %s", i+1, title)
		if view.key == u.ViewName {
			label = "[" + label + "]"
			active = label
		}
		tabs = append(tabs, label)
	}
	if width < 52 {
		return " " + fitCell(active+"  Tab views", width-1)
	}
	return " " + fitCell(strings.Join(tabs, "  "), width-1)
}

func (u *UI) navigationHint() string {
	switch u.ViewName {
	case "ctx":
		return "Tab views  Enter connect  / filter  g/G first/last  ? help"
	case "workers", "paused":
		if !u.Opt.ReadOnly && len(u.M.C.members) == 0 {
			if u.ViewName == "paused" {
				return "Tab views  u restore  R reconcile  / filter  ? help"
			}
			return "Tab views  Enter inspect  / filter  c cordon  a add  ? help"
		}
	}
	return "Tab views  Enter inspect  / filter  g/G first/last  ? help"
}
