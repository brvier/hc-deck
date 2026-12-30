package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/brvier/hc-deck/internal/model"
	"github.com/brvier/hc-deck/internal/theme"
	"github.com/charmbracelet/x/ansi"
)

const (
	formWidth   = 72 // inside of the "new session" dialog
	formFolders = 6  // folders listed in it
)

// dialog returns the open dialog as a framed box, nil when there is none. h is
// the height available.
func (m *Model) dialog(h int) []string {
	switch m.mode {
	case assigning:
		var names []string
		for _, c := range m.choices {
			names = append(names, c.name)
		}
		return m.menu("Assign "+m.target.Address+" to", names, m.choice, "The Herdr app shows it in a new tab.", h)
	case theming:
		var names []string
		for _, n := range theme.Names {
			if a := theme.About[n]; a != "" {
				n = fmt.Sprintf("%-17s %s", n, a)
			}
			names = append(names, n)
		}
		return m.menu("Theme", names, slices.Index(theme.Names, m.theme), "Live preview, enter to keep.", h)
	case creating:
		return m.createDialog(h)
	}
	return nil
}

// inner limits the inside of a box to what the screen can hold.
func (m *Model) inner(w int) int { return max(1, min(w, m.width-4)) }

// frame draws a border around lines, with the title in it. w is the width of
// the inside.
func (m *Model) frame(title string, lines []string, w int) []string {
	title = ansi.Truncate(" "+model.Clean(title)+" ", w, "…")
	side := m.st.frame.Render("│")
	gap := m.st.dialog.Render(" ")
	out := []string{m.st.frame.Render("╭─") + m.st.title.Render(title) +
		m.st.frame.Render(strings.Repeat("─", w+1-ansi.StringWidth(title))+"╮")}
	for _, l := range lines {
		out = append(out, side+gap+m.pad(l, w, m.st.dialog)+gap+side)
	}
	return append(out, m.st.frame.Render("╰"+strings.Repeat("─", w+2)+"╯"))
}

// menu draws a choice in a list, which scrolls when it is too long.
func (m *Model) menu(title string, items []string, at int, hint string, h int) []string {
	w := max(ansi.StringWidth(title)+2, ansi.StringWidth(hint))
	for _, l := range items {
		w = max(w, ansi.StringWidth(l)+2)
	}
	w = m.inner(w)
	room := max(1, min(len(items), h-4)) // borders, blank line and hint
	from := max(0, min(at-room/2, len(items)-room))
	var out []string
	for i := from; i < from+room; i++ {
		st := m.st.dialog
		if i == at {
			st = m.st.choice
		}
		out = append(out, st.Render(fit(" "+items[i], w)))
	}
	return m.frame(title, append(out, "", m.st.soft.Render(fit(hint, w))), w)
}

func (m *Model) createDialog(h int) []string {
	w := m.inner(formWidth)
	mc := m.machines[min(m.formMachine, len(m.machines)-1)]
	st := m.st.dialog
	if m.formField == 0 {
		st = m.st.choice
	}
	for i := range m.form {
		m.form[i].Width = max(1, w-10) // label, and the cursor at the end
	}
	label := func(s string) string { return m.st.soft.Render(fit(s, 9)) }
	field := func(i int) string {
		f := m.form[i]
		if f.Value() == "" {
			f.Width = 0 // else it pads its placeholder without our background
		}
		return f.View()
	}
	out := []string{
		label("Machine") + st.Render("‹ "+mc.Title+" ›"),
		label("Folder") + field(0),
		label("Command") + field(1),
	}
	// The room for folders is always there, so that the box does not jump.
	room := min(formFolders, h-len(out)-3)
	if room < 1 {
		return m.frame("New session", out, w)
	}
	list := make([]string, room)
	if m.formField == 1 {
		names := m.matching()
		switch {
		case m.folders.err != nil:
			list[0] = m.st.soft.Render(fit(model.Clean(m.folders.err.Error()), w))
		case len(names) > room:
			more := fmt.Sprintf("… %d more", len(names)-room+1)
			names = append(names[:room-1:room-1], more)
		}
		for i, n := range names {
			list[i] = m.st.soft.Render(fit(strings.Repeat(" ", 9)+n, w))
		}
	}
	return m.frame("New session", append(append(out, ""), list...), w)
}

// overlay draws box over the middle of lines, which are w wide.
func overlay(lines, box []string, w int) {
	box = box[:min(len(box), len(lines))]
	top := (len(lines) - len(box)) / 2
	for i, b := range box {
		bw := ansi.StringWidth(b)
		x := max(0, (w-bw)/2)
		l := lines[top+i]
		// A wide character cut in two leaves a hole on either side.
		left := ansi.Truncate(l, x, "")
		left += "\x1b[m" + strings.Repeat(" ", max(0, x-ansi.StringWidth(left)))
		right := ansi.TruncateLeft(l, x+bw, "")
		if ansi.StringWidth(right) > w-x-bw { // it keeps the character it cuts
			right = ansi.TruncateLeft(l, x+bw+1, "")
		}
		hole := strings.Repeat(" ", max(0, w-x-bw-ansi.StringWidth(right)))
		lines[top+i] = left + b + "\x1b[m" + hole + right
	}
}
