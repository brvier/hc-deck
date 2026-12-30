package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/brvier/hc-deck/internal/model"
	"github.com/brvier/hc-deck/internal/theme"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const narrow = 70 // below this, one pane at a time

type row struct {
	text    string
	style   lipgloss.Style
	session *model.Session
}

// rows flattens the tree; a filter hides empty groups.
func (m *Model) rows() []row {
	var out []row
	active := strings.TrimSpace(m.filter.Value()) != ""
	for _, mc := range m.machines {
		var inner []row
		for _, sp := range mc.Spaces {
			var lines []row
			for _, s := range sp.Sessions {
				if m.matches(mc, sp, s) {
					lines = append(lines, row{session: &s})
				}
			}
			if len(lines) > 0 || !active {
				inner = append(inner, row{text: "▾ " + sp.Name, style: m.st.space})
				inner = append(inner, lines...)
			}
		}
		if len(inner) == 0 && active {
			continue
		}
		title := mc.Title
		if mc.State != "" {
			title += " (" + mc.State + ")"
		}
		out = append(out, row{text: title, style: m.st.machine})
		out = append(out, inner...)
	}
	return out
}

// fit cuts or pads to an exact width.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

func (m *Model) sessionLine(s model.Session, w int) string {
	mark := "○"
	if s.State != "" {
		mark = "●"
	}
	st, ok := m.st.states[s.State]
	if !ok {
		st = m.st.idle
	}
	left := "  " + strings.Repeat("  ", s.Depth)
	name := fmt.Sprintf(" %-3s %s", s.Local, s.Program)
	state := s.State
	room := w - ansi.StringWidth(left) - 1
	if state != "" {
		room -= ansi.StringWidth(state) + 1
	}
	base := m.st.side
	if s.Address == m.selected {
		base = m.st.selected
		if m.palette == nil { // reversed colours: the status would not be readable
			st = base
		} else {
			st = st.Background(base.GetBackground())
		}
	}
	line := base.Render(left) + st.Render(mark) + base.Render(fit(name, room))
	if state != "" {
		line += st.Render(" " + state)
	}
	return ansi.Truncate(line, w, "")
}

func (m *Model) listView(w, h int) []string {
	rows := m.rows()
	at := 0
	for i, r := range rows {
		if r.session != nil && r.session.Address == m.selected {
			at = i
		}
	}
	// Keep the selection on screen, with its two headings when possible.
	if at-2 < m.offset {
		m.offset = max(0, at-2)
	}
	if at >= m.offset+h {
		m.offset = at - h + 1
	}
	m.offset = max(0, min(m.offset, len(rows)-h))
	var out []string
	for i := m.offset; i < len(rows) && len(out) < h; i++ {
		if r := rows[i]; r.session != nil {
			out = append(out, m.sessionLine(*r.session, w))
		} else {
			out = append(out, r.style.Render(fit(r.text, w)))
		}
	}
	return out
}

// sessionView draws the session, below a title line.
func (m *Model) sessionView(w, h int) []string {
	s, ok := m.current()
	if !ok {
		return nil
	}
	focused := m.router.Focused()
	head := s.Address + " · " + s.Program
	if s.State != "" {
		head += " · " + s.State
	}
	if s.Title != "" {
		head += " · " + s.Title
	}
	if m.live != nil {
		if n := m.live.screen.Scrolled(); n > 0 {
			head = fmt.Sprintf("↑ %d lines · ", n) + head
		}
	}
	head = fit(" "+model.Clean(head), w)
	if focused {
		head = m.st.headFocused.Render(head)
	} else {
		head = m.st.head.Render(head)
	}
	out := []string{head}
	switch {
	case m.live != nil && m.live.address == s.Address:
		out = append(out, m.live.screen.View(w, h-1, focused, m.palette)...)
	case m.err != nil:
		out = append(out, "", m.st.danger.Render(fit(" "+model.Clean(m.err.Error()), w)))
	}
	return out
}

// menu draws a choice in a list.
func (m *Model) menu(title string, lines []string, at int, hint string, w int) []string {
	out := []string{m.st.title.Render(fit(" "+title, w)), ""}
	for i, l := range lines {
		st := m.st.body
		if i == at {
			st = m.st.choice
		}
		out = append(out, st.Render(fit("  "+l, w)))
	}
	return append(out, "", m.st.soft.Render(fit(" "+hint, w)))
}

func (m *Model) assignView(w int) []string {
	var names []string
	for _, c := range m.choices {
		names = append(names, c.name)
	}
	return m.menu("Assign "+m.target.Address+" to", names, m.choice, "The Herdr app shows it in a new tab.", w)
}

func (m *Model) themeView(w, h int) []string {
	var names []string
	for _, n := range theme.Names {
		if a := theme.About[n]; a != "" {
			n = fmt.Sprintf("%-17s %s", n, a)
		}
		names = append(names, n)
	}
	out := m.menu("Theme", names, slices.Index(theme.Names, m.theme), "Live preview, enter to keep.", w)
	// The session stays visible below, to judge on the real thing.
	if room := h - len(out) - 1; m.live != nil && room > 0 {
		out = append(append(out, ""), m.live.screen.View(w, room, false, m.palette)...)
	}
	return out
}

func (m *Model) createView(w int) []string {
	mc := m.machines[min(m.formMachine, len(m.machines)-1)]
	st := m.st.body
	if m.formField == 0 {
		st = m.st.choice
	}
	for i := range m.form {
		m.form[i].Width = max(5, w-14)
	}
	label := func(s string) string { return m.st.soft.Render(fit(" "+s, 11)) }
	return []string{
		m.st.title.Render(fit(" New session", w)), "",
		label("Machine") + st.Render("‹ "+mc.Title+" ›"),
		label("Folder") + m.form[0].View(),
		label("Command") + m.form[1].View(),
	}
}

func (m *Model) footer() string {
	switch {
	case m.connErr != nil:
		return m.st.footError.Render(fit(model.Clean(m.connErr.Error()), m.width))
	case m.notice != "":
		return m.st.footText.Render(fit(model.Clean(m.notice), m.width))
	case m.mode == filtering:
		return m.pad(m.filter.View(), m.width, m.st.footText)
	}
	if m.router.Focused() {
		return m.st.foot.Render(fit("ctrl+alt+← or ctrl+\\ list  alt+↑↓ other session  shift+page history", m.width))
	}
	help := "↑↓ choose  enter type in the session  a assign  n new  / filter  t theme  q quit"
	switch m.mode {
	case assigning:
		help = "↑↓ choose  enter assign  esc cancel"
	case theming:
		help = "↑↓ try  enter keep  esc cancel"
	case creating:
		help = "tab next field  ←→ machine  enter create  esc cancel"
	default:
		if f := m.filter.Value(); f != "" {
			help = "filter: " + f + "  (esc to clear)"
		}
	}
	return m.st.foot.Render(fit(help, m.width))
}

// pad brings an already coloured segment to a width, with the background of st.
func (m *Model) pad(s string, w int, st lipgloss.Style) string {
	n := ansi.StringWidth(s)
	if n > w {
		return ansi.Truncate(s, w, "")
	}
	if n < w {
		s += st.Render(strings.Repeat(" ", w-n))
	}
	return s
}

// layout shares the width. On a small screen, the list and the session each
// take the whole space, in turn.
func (m *Model) layout() (split bool, list, session int) {
	if m.width < narrow {
		return false, m.width, m.width
	}
	list = max(26, min(m.width/4, 44))
	return true, list, m.width - list - 1
}

// View draws the whole screen.
func (m *Model) View() string {
	if m.width < 10 || m.height < 3 {
		return ""
	}
	h := m.height - 1
	var left, right []string
	first := m.st.side
	split, lw, rw := m.layout()
	switch m.mode {
	case assigning:
		right = m.assignView(rw)
	case creating:
		right = m.createView(rw)
	case theming:
		right = m.themeView(rw, h)
	default:
		if split || m.router.Focused() {
			right = m.sessionView(rw, h)
		}
	}
	switch {
	case !split && right != nil:
		left, right = right, nil
		first = m.st.body
	case !m.loaded:
		left = []string{m.st.idle.Render("Connecting to herdr-core…")}
	default:
		left = m.listView(lw, h)
	}
	var b strings.Builder
	for i := range h {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		if split {
			b.WriteString(m.pad(l, lw, first) + m.st.border.Render("│") + m.pad(r, rw, m.st.body))
		} else {
			b.WriteString(m.pad(l, lw, first))
		}
		b.WriteByte('\n')
	}
	return b.String() + m.footer()
}
