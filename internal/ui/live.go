package ui

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/brvier/hc-deck/internal/hc"
	"github.com/brvier/hc-deck/internal/term"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/muesli/termenv"
)

const (
	openDelay   = 120 * time.Millisecond // time to move through the list
	retryDelay  = 2 * time.Second
	frameDelay  = 8 * time.Millisecond
	historySize = 2000
	deafDelay   = 700 * time.Millisecond
)

type (
	openDue   struct{ id int }
	openedMsg struct {
		id   int
		live *live
		err  error
	}
	dirtyMsg struct{ live *live }
	endedMsg struct {
		live   *live
		reason string
		err    error
	}
)

// live is a session open in the pane. It receives the keyboard.
type live struct {
	address    string
	control    bool
	cols, rows int
	confirmed  bool // the core has announced our size
	stream     *hc.Stream
	screen     *term.Screen
	dirty      atomic.Bool
	send       func(tea.Msg)
}

// paint asks for a redraw: only one pending, whatever the throughput.
func (l *live) paint() {
	if l.dirty.CompareAndSwap(false, true) {
		time.AfterFunc(frameDelay, func() { l.send(dirtyMsg{l}) })
	}
}

func (l *live) Key(p []byte) {
	l.screen.Scroll(0)
	l.stream.Input(p) // a broken connection is reported by Run
}

func (l *live) Mouse(button, x, y int, release bool) {
	if b := l.screen.Mouse(button, x, y, release); b != nil {
		l.stream.Input(b)
	}
	l.paint() // the wheel may have scrolled the history
}

func (l *live) Page(n int) {
	l.screen.Scroll(n * max(1, l.rows-2))
	l.paint()
}

func (l *live) AppCursor() bool      { return l.screen.AppCursor() }
func (l *live) BracketedPaste() bool { return l.screen.BracketedPaste() }

func (l *live) close() {
	if l.stream != nil {
		l.stream.Close()
	}
	l.screen.Close()
}

// colors reads the terminal's colours, so that programs choose their light
// or dark theme.
func colors() hc.Display {
	hex := func(c termenv.Color) string {
		if c == nil {
			return ""
		}
		rgb := termenv.ConvertToRGB(c)
		return rgb.Hex()
	}
	return hc.Display{Fg: hex(termenv.ForegroundColor()), Bg: hex(termenv.BackgroundColor())}
}

// pane returns the size of the session's content.
func (m *Model) pane() (cols, rows int) {
	_, _, w := m.layout()
	return max(1, w), max(1, m.height-2)
}

func (m *Model) place() {
	split, lw, _ := m.layout()
	x := 0
	if split {
		x = lw + 1
	}
	w, h := m.pane()
	m.router.Area(x, 1, w, h)
}

// suits tells whether the open session is still the right one.
func (m *Model) suits() bool {
	l := m.live
	if l == nil || l.address != m.selected {
		return false
	}
	cols, rows := m.pane()
	if m.router.Focused() && !l.control {
		return false
	}
	return !l.control || (l.cols == cols && l.rows == rows)
}

// show displays the chosen session, after a short delay.
func (m *Model) show() tea.Cmd {
	if m.width == 0 || m.selected == m.want && (m.suits() || m.live == nil) {
		return nil
	}
	return m.reopen(openDelay)
}

func (m *Model) reopen(d time.Duration) tea.Cmd {
	m.openID++
	m.want, m.err = m.selected, nil
	if m.live != nil && m.live.address != m.selected {
		m.closeLive()
	}
	if m.selected == "" {
		return nil
	}
	id := m.openID
	return tea.Tick(d, func(time.Time) tea.Msg { return openDue{id} })
}

func (m *Model) closeLive() {
	if m.live != nil {
		m.live.close()
		m.live = nil
	}
}

func (m *Model) open() tea.Cmd {
	cols, rows := m.pane()
	id, c := m.openID, m.client
	l := &live{address: m.want, control: m.router.Focused(), cols: cols, rows: rows, send: m.send}
	o := hc.AttachOptions{Address: l.address, Cols: cols, Rows: rows, Control: l.control, History: historySize, Display: m.display()}
	return func() tea.Msg {
		s, err := c.Attach(context.Background(), o)
		if err != nil {
			return openedMsg{id, nil, err}
		}
		l.stream = s
		l.screen = term.New(cols, rows, func(b []byte) { s.Reply(b) })
		return openedMsg{id, l, nil}
	}
}

func (m *Model) run(l *live) {
	l.screen.Clipboard = func(osc string) {
		if m.router.Focused() {
			m.tty(osc)
		}
	}
	go func() {
		reason, err := l.stream.Run(func(b []byte) {
			l.screen.Write(b)
			l.paint()
		}, func(cols, rows int) {
			l.screen.Resize(cols, rows)
			l.paint()
		})
		m.send(endedMsg{l, reason, err})
	}()
}

func (m *Model) liveMsg(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case openDue:
		if msg.id == m.openID {
			return m.open()
		}
	case openedMsg:
		if msg.id != m.openID {
			if msg.live != nil {
				msg.live.close()
			}
			return nil
		}
		if msg.err != nil {
			m.closeLive()
			m.err = msg.err
			m.router.Blur()
			return nil
		}
		m.closeLive()
		m.live = msg.live
		m.run(m.live)
		if m.live.control {
			m.router.SetTarget(m.live)
		}
		if !m.suits() { // the size or the focus changed in the meantime
			return m.reopen(0)
		}
	case dirtyMsg:
		msg.live.dirty.Store(false)
	case endedMsg:
		if msg.live != m.live {
			return nil
		}
		m.interrupt()
		m.closeLive()
		if msg.err == nil && msg.reason != "" {
			m.err = fmt.Errorf("session ended (%s)", msg.reason)
		} else {
			m.err = fmt.Errorf("stream interrupted, trying again")
		}
		err := m.err
		cmd := m.reopen(retryDelay)
		m.err = err
		return cmd
	}
	return nil
}

// interrupt takes the keyboard back from a session that stopped by itself. What
// the user is typing must go neither to the next session, nor to the shortcuts
// of the list.
func (m *Model) interrupt() {
	if m.router.Focused() {
		m.deafUntil = time.Now().Add(deafDelay)
	}
	m.router.Blur()
}

// focus gives the keyboard to the chosen session.
func (m *Model) focus() tea.Cmd {
	s, ok := m.current()
	if !ok {
		return nil
	}
	if s.Address == m.self {
		m.notice = "hc-deck runs in this session"
		return nil
	}
	m.router.Focus()
	if m.suits() {
		m.router.SetTarget(m.live)
		return nil
	}
	return m.reopen(0)
}

// act runs a shortcut typed from within a session.
func (m *Model) act(a term.Action) tea.Cmd {
	d := 1
	switch a {
	case term.Leave:
		return nil // the list already has the keyboard back
	case term.Previous:
		d = -1
	}
	if cmd := m.move(d); cmd != nil {
		if m.selected == m.self {
			m.router.Blur()
		}
		return cmd
	}
	if m.live != nil { // already at the end of the list
		m.router.SetTarget(m.live)
	}
	return nil
}

// follow records what is seen, and lets go when another screen takes over.
func (m *Model) follow() {
	if m.router.Focused() && m.live != nil && m.live.address != m.selected {
		m.interrupt()
	}
	l := m.live
	if l == nil || !l.control {
		return
	}
	for _, t := range m.snap.Terminals {
		if t.Address != l.address {
			continue
		}
		same := t.Cols == l.cols && t.Rows == l.rows
		if l.confirmed && !same {
			if m.router.Focused() {
				m.notice = "Another screen took over this session, enter to take it back"
				m.interrupt()
			}
			l.close()
			m.live, m.want = nil, ""
			return
		}
		l.confirmed = l.confirmed || same
		if m.router.Focused() && m.seen[t.Address] != t.Turn {
			m.seen[t.Address] = t.Turn
			m.machines = m.build()
		}
	}
}

func (m *Model) mouse(e tea.MouseMsg) tea.Cmd {
	if m.mode != browsing {
		return nil
	}
	split, lw, _ := m.layout()
	if split && e.X > lw {
		if e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft {
			return m.focus()
		}
		if m.live != nil {
			switch e.Button {
			case tea.MouseButtonWheelUp:
				m.live.screen.Scroll(3)
			case tea.MouseButtonWheelDown:
				m.live.screen.Scroll(-min(3, m.live.screen.Scrolled()))
			}
		}
		return nil
	}
	switch {
	case e.Button == tea.MouseButtonWheelUp:
		return m.move(-1)
	case e.Button == tea.MouseButtonWheelDown:
		return m.move(1)
	case e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft:
		rows := m.rows()
		if i := m.offset + e.Y; e.Y < m.height-1 && i < len(rows) && rows[i].session != nil {
			m.selected = rows[i].session.Address
			return m.show()
		}
	}
	return nil
}

// syncKeyboard puts the terminal in the keyboard protocol the session expects
// (shift+enter, for instance), and resets it for the list.
func (m *Model) syncKeyboard() {
	flags := 0
	if m.live != nil && m.router.Focused() {
		flags = m.live.screen.KeyboardFlags()
	}
	if flags != m.flags {
		m.flags = flags
		m.tty(fmt.Sprintf("\x1b[=%d;1u", flags))
	}
}

func (m *Model) quit() tea.Cmd {
	m.router.Blur()
	return tea.Quit
}
