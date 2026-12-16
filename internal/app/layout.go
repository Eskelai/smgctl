package app

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type workerColumn struct {
	title string
	width int
	value func(Obj) string
}

func workerNameCell(worker Obj, width int) string {
	display := safeText(name(worker))
	if width > 1 && ansi.StringWidth(display) > width && strings.Contains(display, "/") {
		return ansi.TruncateLeft(display, ansi.StringWidth(display)-width+1, "…")
	}
	return fitCell(display, width)
}

func fitCell(value string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(safeText(value), width, "…")
}

func identityColumns(nameWidth int) []workerColumn {
	return []workerColumn{
		{"NAME", nameWidth, func(w Obj) string { return workerNameCell(w, nameWidth) }},
		{"STATUS", 12, dashboardStatus},
	}
}

func dashboardColumns(width int) []workerColumn {
	if width < 57 {
		return identityColumns(max(1, width-17))
	}
	columns := append(identityColumns(24), workerColumn{"TYPE", 14, workerType})
	if width >= 100 {
		columns = append(columns, workerColumn{"RANKS", 5, rankDisplay},
			workerColumn{"LOAD", 5, func(w Obj) string { return cell(w, "load") }})
	}
	if width >= 120 {
		columns = append(columns, workerColumn{"MODEL", 24, workerModels},
			workerColumn{"URL", width - 99, func(w Obj) string { return cell(w, "url") }})
	} else if width >= 60 {
		used := 0
		for _, c := range columns {
			used += c.width + 2
		}
		columns = append(columns, workerColumn{"MODEL", width - used - 3, workerModels})
	}
	return columns
}

func meshColumns(width int) []workerColumn {
	if width < 49 {
		return identityColumns(max(1, width-17))
	}
	columns := identityColumns(24)
	remaining := width - 43
	if width >= 100 {
		columns = append(columns, workerColumn{"TYPE", 14, workerType})
		remaining -= 16
	}
	return append(columns, workerColumn{"MEMBERS", remaining, func(w Obj) string { return cell(w, "membership") }})
}

func workerLine(columns []workerColumn, row Obj) string {
	var line strings.Builder
	for i, col := range columns {
		if i > 0 {
			line.WriteString("  ")
		}
		value := col.title
		if row != nil {
			value = col.value(row)
		}
		value = fitCell(value, col.width)
		line.WriteString(value)
		if i < len(columns)-1 {
			line.WriteString(strings.Repeat(" ", col.width-ansi.StringWidth(value)))
		}
	}
	return line.String()
}
