// Package ui draws the list of sessions and the live one.
package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/brvier/hc-deck/internal/hc"
	"github.com/brvier/hc-deck/internal/model"
	"github.com/brvier/hc-deck/internal/term"
	"github.com/brvier/hc-deck/internal/theme"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

type mode int

const (
	browsing mode = iota
	filtering
	assigning
	creating
	theming
)

type (
	updateMsg   hc.Update
	actionMsg   term.Action
	assignedMsg struct{ err error }
	createdMsg  struct {
		address string
		err     error
	}
)

// choice is a line of the assign dialog; an empty ID creates a space.
type choice struct{ id, name string }

// Model is the state of the interface.
type Model struct {
	client  *hc.Client
	updates chan hc.Update
	self    string // terminal hc-deck runs in, when it is itself inside hc

	snap     hc.Snapshot
	loaded   bool
	seen     map[string]uint64
	machines []model.Machine

	selected string
	offset   int
	width    int
	height   int
	mode     mode
	filter   textinput.Model

	router *term.Router
	send   func(tea.Msg)
	tty    func(string) // writes straight to the user's terminal
	colors hc.Display   // those of the terminal

	theme   string
	before  string // theme to go back to on cancel
	st      styles
	palette *term.Palette

	live   *live // session shown on the right
	openID int   // last opening requested
	want   string
	err    error // why want is not shown
	flags  int   // keyboard protocol active in the terminal

	deafUntil time.Time // keys are ignored until then

	target  model.Session // session to assign
	choices []choice
	choice  int

	form        [2]textinput.Model // folder, command
	formField   int                // 0: machine, then form
	formMachine int
	folders     listing // what the folder field can be completed with
	completing  bool    // tab was pressed before the listing came

	connErr error
	notice  string
}

func newModel(c *hc.Client) *Model {
	m := &Model{client: c, updates: make(chan hc.Update), seen: map[string]uint64{}, self: os.Getenv("HC_TERMINAL_ID")}
	m.router = &term.Router{File: os.Stdin, Act: func(a term.Action) { m.send(actionMsg(a)) }}
	m.send, m.tty = func(tea.Msg) {}, func(string) {}
	m.filter = textinput.New()
	m.filter.Prompt = "/ "
	for i := range m.form {
		m.form[i] = textinput.New()
		m.form[i].Prompt = ""
	}
	m.form[0].Placeholder = "home folder"
	m.form[1].Placeholder = "shell"
	m.setTheme(theme.Default)
	return m
}

// Run shows the interface until the user quits it.
func Run(c *hc.Client) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := newModel(c)
	m.colors = colors()
	name, err := theme.Load()
	if err != nil {
		m.notice = err.Error()
	}
	m.setTheme(name)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithInput(m.router))
	m.send = p.Send
	m.tty = func(s string) { os.Stdout.WriteString(s) }
	go c.Watch(ctx, m.updates)
	_, err = p.Run()
	m.closeLive()
	return err
}

func (m *Model) Init() tea.Cmd { return m.listen() }

func (m *Model) listen() tea.Cmd {
	return func() tea.Msg { return updateMsg(<-m.updates) }
}

// rebuild rebuilds the tree and keeps a valid selection.
func (m *Model) rebuild() tea.Cmd {
	before := m.sessions()
	at := indexOf(before, m.selected)
	m.machines = m.build()
	now := m.sessions()
	if indexOf(now, m.selected) < 0 {
		m.selected = ""
		if len(now) > 0 {
			m.selected = now[max(0, min(at, len(now)-1))].Address
		}
	}
	m.follow()
	return m.show()
}

func (m *Model) matches(mc model.Machine, sp model.Space, s model.Session) bool {
	q := strings.ToLower(strings.TrimSpace(m.filter.Value()))
	hay := strings.ToLower(strings.Join([]string{mc.Title, sp.Name, s.Local, s.Program, s.State, s.Title, s.Cwd}, " "))
	for _, w := range strings.Fields(q) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// sessions returns the visible sessions, in display order.
func (m *Model) sessions() []model.Session {
	var out []model.Session
	for _, r := range m.rows() {
		if r.session != nil {
			out = append(out, *r.session)
		}
	}
	return out
}

func indexOf(l []model.Session, address string) int {
	for i, s := range l {
		if s.Address == address {
			return i
		}
	}
	return -1
}

func (m *Model) current() (model.Session, bool) {
	l := m.sessions()
	if i := indexOf(l, m.selected); i >= 0 {
		return l[i], true
	}
	return model.Session{}, false
}

func (m *Model) move(d int) tea.Cmd {
	l := m.sessions()
	if len(l) == 0 {
		return nil
	}
	i := max(0, min(indexOf(l, m.selected)+d, len(l)-1))
	if l[i].Address == m.selected {
		return nil
	}
	m.selected = l[i].Address
	return m.show()
}

// Update handles an event.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	m.syncKeyboard()
	return m, cmd
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.place()
		return m.show()
	case updateMsg:
		m.connErr = msg.Err
		if msg.Err != nil {
			return m.listen()
		}
		m.snap, m.loaded = msg.Snap, true
		return tea.Batch(m.rebuild(), m.listen())
	case openDue, openedMsg, dirtyMsg, endedMsg:
		return m.liveMsg(msg)
	case actionMsg:
		return m.act(term.Action(msg))
	case tea.MouseMsg:
		return m.mouse(msg)
	case foldersMsg:
		return m.foldersMsg(listing(msg))
	case assignedMsg:
		m.notice = "Session assigned"
		if msg.err != nil {
			m.notice = "Assign: " + msg.err.Error()
		}
	case createdMsg:
		if msg.err != nil {
			m.notice = "New session: " + msg.err.Error()
			return nil
		}
		m.notice = "Session " + model.Clean(msg.address) + " created"
		m.filter.SetValue("")
		// The session may only come with the next snapshot: wait for it.
		m.snap.Terminals = appendMissing(m.snap.Terminals, msg.address)
		m.selected = msg.address
		return tea.Batch(m.rebuild(), m.focus())
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m.quit()
		}
		if time.Now().Before(m.deafUntil) {
			return nil
		}
		m.notice = ""
		switch m.mode {
		case filtering:
			return m.filterKey(msg)
		case assigning:
			return m.assignKey(msg)
		case creating:
			return m.createKey(msg)
		case theming:
			return m.themeKey(msg)
		}
		return m.browseKey(msg)
	}
	return nil
}

func appendMissing(l []hc.Terminal, address string) []hc.Terminal {
	for _, t := range l {
		if t.Address == address {
			return l
		}
	}
	return append(l[:len(l):len(l)], hc.Terminal{Address: address, State: "live"})
}

func (m *Model) browseKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "q":
		return m.quit()
	case "up", "k", "alt+up":
		return m.move(-1)
	case "down", "j", "alt+down":
		return m.move(1)
	case "pgup":
		return m.move(-10)
	case "pgdown":
		return m.move(10)
	case "home", "g":
		return m.move(-1 << 20)
	case "end", "G":
		return m.move(1 << 20)
	case "esc":
		m.filter.SetValue("")
		return m.rebuild()
	case "/":
		m.mode = filtering
		return m.filter.Focus()
	case "enter", "right", "l", "ctrl+alt+right":
		return m.focus()
	case "a":
		m.startAssign()
	case "n":
		return m.startCreate()
	case "t":
		m.mode, m.before = theming, m.theme
	}
	return nil
}

func (m *Model) filterKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		m.filter.SetValue("")
		fallthrough
	case "enter":
		m.filter.Blur()
		m.mode = browsing
		return m.rebuild()
	case "up":
		return m.move(-1)
	case "down":
		return m.move(1)
	}
	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(k)
	return tea.Batch(cmd, m.rebuild())
}

func (m *Model) startAssign() {
	s, ok := m.current()
	if !ok {
		return
	}
	if s.SpaceID != "" {
		m.notice = "Already in a space: move it from the Herdr app"
		return
	}
	if s.Depth > 0 {
		m.notice = "Started by another session: it follows the space of that one"
		return
	}
	m.target, m.choices, m.choice = s, nil, 0
	for _, mc := range m.machines {
		if mc.Name != s.Machine {
			continue
		}
		for _, sp := range mc.Spaces {
			if sp.ID != "" {
				m.choices = append(m.choices, choice{sp.ID, sp.Name})
			}
		}
	}
	m.choices = append(m.choices, choice{"", "New space"})
	m.mode = assigning
}

func (m *Model) assignKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc", "q":
		m.mode = browsing
	case "up", "k":
		m.choice = max(0, m.choice-1)
	case "down", "j":
		m.choice = min(len(m.choices)-1, m.choice+1)
	case "enter":
		m.mode = browsing
		c, addr, space := m.client, m.target.Address, m.choices[m.choice].id
		return func() tea.Msg {
			return assignedMsg{c.Assign(context.Background(), addr, space)}
		}
	}
	return nil
}

// themeKey tries each theme on the whole screen, session included.
func (m *Model) themeKey(k tea.KeyMsg) tea.Cmd {
	i := max(0, slices.Index(theme.Names, m.theme))
	switch k.String() {
	case "up", "k":
		m.setTheme(theme.Names[max(0, i-1)])
	case "down", "j":
		m.setTheme(theme.Names[min(len(theme.Names)-1, i+1)])
	case "esc", "q":
		m.mode = browsing
		m.setTheme(m.before)
	case "enter":
		m.mode = browsing
		m.notice = "Theme " + m.theme
		if err := theme.Save(m.theme); err != nil {
			m.notice = "Theme not saved: " + err.Error()
		}
		if m.live != nil && m.live.control {
			return m.reopen(0) // tell the program about the new colours
		}
	}
	return nil
}

func (m *Model) startCreate() tea.Cmd {
	if !m.loaded {
		return nil
	}
	m.mode, m.formField, m.formMachine = creating, 1, 0
	m.form[0].SetValue("")
	m.form[1].SetValue("")
	if s, ok := m.current(); ok {
		for i, mc := range m.machines {
			if mc.Name == s.Machine {
				m.formMachine = i
				m.form[0].SetValue(s.Cwd)
			}
		}
	}
	m.folders, m.completing = listing{}, false
	return tea.Batch(m.focusField(), m.lookup())
}

func (m *Model) focusField() tea.Cmd {
	var cmd tea.Cmd
	for i := range m.form {
		m.form[i].Blur()
		if i == m.formField-1 {
			m.form[i].CursorEnd()
			cmd = m.form[i].Focus()
		}
	}
	return cmd
}

func (m *Model) createKey(k tea.KeyMsg) tea.Cmd {
	m.completing = false
	if m.formField == 1 && k.String() == "tab" {
		return m.complete()
	}
	switch k.String() {
	case "esc":
		m.mode = browsing
		return nil
	case "tab", "down":
		m.formField = (m.formField + 1) % 3
		return m.focusField()
	case "shift+tab", "up":
		m.formField = (m.formField + 2) % 3
		return m.focusField()
	case "enter":
		mc := m.machines[min(m.formMachine, len(m.machines)-1)]
		if mc.State != "" {
			m.notice = mc.Title + " : " + mc.State
			return nil
		}
		m.mode = browsing
		c, line := m.client, m.form[1].Value()
		dir, err := folder(mc.Name, m.form[0].Value())
		return func() tea.Msg {
			if err != nil {
				return createdMsg{"", err}
			}
			addr, err := c.Run(context.Background(), mc.Name, dir, line)
			return createdMsg{addr, err}
		}
	}
	if m.formField == 0 {
		d := 0
		switch k.String() {
		case "left":
			d = -1
		case "right", " ":
			d = 1
		}
		if d != 0 {
			n := len(m.machines)
			m.formMachine = (m.formMachine + d + n) % n
			m.form[0].SetValue("") // a folder of another machine makes no sense here
			return m.lookup()
		}
		return nil
	}
	i := m.formField - 1
	var cmd tea.Cmd
	m.form[i], cmd = m.form[i].Update(k)
	return tea.Batch(cmd, m.lookup())
}

// folder returns an absolute path. Without a folder it is the home folder; on
// another machine, only its core knows it.
func folder(machine, dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if machine != "" {
		if dir == "~" {
			dir = ""
		}
		if dir != "" && !filepath.IsAbs(dir) {
			return "", fmt.Errorf("absolute path expected on %s", machine)
		}
		if dir != "" {
			dir = filepath.Clean(dir) // completion leaves a slash at the end
		}
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if dir == "" || dir == "~" {
		return home, nil
	}
	if rest, ok := strings.CutPrefix(dir, "~/"); ok {
		return filepath.Join(home, rest), nil
	}
	return filepath.Abs(dir)
}

func (m *Model) build() []model.Machine { return model.Build(m.snap, m.seen) }
