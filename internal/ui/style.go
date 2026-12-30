package ui

import (
	"github.com/brvier/hc-deck/internal/hc"
	"github.com/brvier/hc-deck/internal/term"
	"github.com/brvier/hc-deck/internal/theme"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
)

// styles are the colours of the interface. Every style carries its background: a
// segment without one would leave a hole.
type styles struct {
	side, machine, space, idle, selected lipgloss.Style // the list
	states                               map[string]lipgloss.Style
	border                               lipgloss.Style
	body, danger                         lipgloss.Style // the right pane
	dialog, frame, title, soft, choice   lipgloss.Style // the dialogs
	head, headFocused                    lipgloss.Style
	foot, footText, footError            lipgloss.Style
}

// newStyles returns the styles of a palette; nil keeps the terminal's.
func newStyles(p *theme.Palette) styles {
	n := lipgloss.NewStyle()
	if p == nil {
		c := func(i string) lipgloss.Style { return n.Foreground(lipgloss.Color(i)) }
		dim, bold, invert := n.Faint(true), n.Bold(true), n.Reverse(true)
		return styles{
			side: n, machine: bold, space: c("4"), idle: dim, selected: invert,
			states: map[string]lipgloss.Style{"working": c("3"), "blocked": c("1").Bold(true), "error": c("1"), "done": c("2")},
			border: dim, body: n, danger: c("1"),
			dialog: n, frame: c("4"), title: bold, soft: dim, choice: invert,
			head: dim, headFocused: invert, foot: dim, footText: n, footError: c("1"),
		}
	}
	on := func(fg, bg string) lipgloss.Style {
		return n.Foreground(lipgloss.Color(fg)).Background(lipgloss.Color(bg))
	}
	red, green, yellow := p.Normal[0], p.Normal[1], p.Normal[2]
	return styles{
		side: on(p.Fg, p.Side), machine: on(p.Bright, p.Side).Bold(true), space: on(p.Accent, p.Side),
		idle: on(p.Soft, p.Side), selected: on(p.Bright, p.Select).Bold(true),
		states: map[string]lipgloss.Style{
			"working": on(yellow, p.Side), "blocked": on(red, p.Side).Bold(true),
			"error": on(red, p.Side), "done": on(green, p.Side),
		},
		border: on(p.Muted, p.Side),
		body:   on(p.Fg, p.Bg), danger: on(red, p.Bg),
		dialog: on(p.Fg, p.Side), frame: on(p.Accent, p.Side), title: on(p.Bright, p.Side).Bold(true),
		soft: on(p.Soft, p.Side), choice: on(p.Bright, p.Select).Bold(true),
		head: on(p.Soft, p.Side), headFocused: on(p.Bg, p.Accent).Bold(true),
		foot: on(p.Soft, p.Side), footText: on(p.Fg, p.Side), footError: on(red, p.Side),
	}
}

// setTheme applies a theme to the interface and to the content of sessions.
func (m *Model) setTheme(name string) {
	m.theme = name
	p := theme.Get(name, m.colors.Bg)
	m.st, m.palette = newStyles(p), nil
	if p != nil {
		m.palette = term.NewPalette(p.Fg, p.Bg, p.Ansi())
	}
	input := func(t *textinput.Model, st, hint lipgloss.Style) {
		t.TextStyle, t.PromptStyle, t.PlaceholderStyle = st, st, hint
		t.Cursor.TextStyle, t.Cursor.Style = st, st
	}
	input(&m.filter, m.st.footText, m.st.foot)
	for i := range m.form {
		input(&m.form[i], m.st.dialog, m.st.soft)
	}
}

// display tells programs the colours they will really have.
func (m *Model) display() hc.Display {
	if p := theme.Get(m.theme, m.colors.Bg); p != nil {
		return hc.Display{Fg: p.Fg, Bg: p.Bg}
	}
	return m.colors
}
