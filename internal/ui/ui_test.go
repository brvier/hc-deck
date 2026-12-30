package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/brvier/hc-deck/internal/hc"
	"github.com/brvier/hc-deck/internal/term"
	"github.com/brvier/hc-deck/internal/theme"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func loaded(n int) *Model {
	m := newModel(&hc.Client{Socket: "/no/where"})
	m.self = ""
	s := hc.Snapshot{Core: "pc", Machines: []hc.Machine{{Name: "srv", State: "connected"}, {Name: "off", State: "unreachable"}}}
	for i := range n {
		s.Terminals = append(s.Terminals, hc.Terminal{Address: fmt.Sprint("t", i), State: "live", Title: "日本語 é \x1b[31m", Cwd: "/tmp", Argv: []string{"prog"}})
	}
	m.Update(updateMsg{Snap: s})
	return m
}

func press(m *Model, keys ...string) {
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		for t, name := range map[tea.KeyType]string{tea.KeyEnter: "enter", tea.KeyEsc: "esc", tea.KeyDown: "down", tea.KeyTab: "tab", tea.KeyRight: "right"} {
			if name == k {
				msg = tea.KeyMsg{Type: t}
			}
		}
		m.Update(msg)
	}
}

// The screen always has exactly the size of the terminal, in every mode.
func TestViewSize(t *testing.T) {
	for _, keys := range [][]string{nil, {"a"}, {"n"}, {"t"}, {"/", "t"}, {"G"}, {"n", "tab"}} {
		for _, n := range []int{0, 1, 60} {
			for _, w := range []int{20, 69, 70, 200} {
				for _, h := range []int{3, 12, 40} {
					m := loaded(n)
					m.Update(tea.WindowSizeMsg{Width: w, Height: h})
					press(m, keys...)
					if n > 0 {
						scr := term.New(150, 50, func([]byte) {})
						defer scr.Close()
						scr.Write([]byte(strings.Repeat("\x1b[44mline 日本 ", 200)))
						m.live = &live{address: m.selected, screen: scr}
					}
					lines := strings.Split(m.View(), "\n")
					if len(lines) != h {
						t.Fatalf("%v n=%d %dx%d: %d lines", keys, n, w, h, len(lines))
					}
					for _, l := range lines {
						if ansi.StringWidth(l) > w {
							t.Fatalf("%v n=%d %dx%d: too wide: %q", keys, n, w, h, l)
						}
					}
				}
			}
		}
	}
}

func TestSelection(t *testing.T) {
	m := loaded(40)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 10})
	press(m, "G")
	if m.selected != "t39" || !strings.Contains(m.View(), "t39") {
		t.Error(m.selected)
	}
	// The chosen session disappears: stay in the same place.
	s := m.snap
	s.Terminals = s.Terminals[:39]
	m.Update(updateMsg{Snap: s})
	if m.selected != "t38" {
		t.Error(m.selected)
	}
	press(m, "/", "t", "1", "2", "enter")
	if l := m.sessions(); len(l) != 1 || m.selected != "t12" {
		t.Error(l)
	}
	press(m, "esc")
	if len(m.sessions()) != 39 || m.selected != "t12" {
		t.Error(m.selected)
	}
}

func TestLostCore(t *testing.T) {
	m := loaded(2)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 10})
	m.Update(updateMsg{Err: fmt.Errorf("cut off")})
	if v := m.View(); !strings.Contains(v, "cut off") || !strings.Contains(v, "t1") {
		t.Error("the list must stay visible, with the error")
	}
}

func TestCreateOnOfflineMachine(t *testing.T) {
	m := loaded(1)
	press(m, "n", "down", "down", "right", "right", "enter")
	if m.mode != creating || !strings.Contains(m.notice, "unreachable") {
		t.Error(m.mode, m.notice)
	}
}

func TestFolder(t *testing.T) {
	home, _ := os.UserHomeDir()
	for _, c := range []struct{ machine, in, want string }{
		{"", "", home}, {"", "~/a", home + "/a"}, {"", "/x", "/x"}, {"srv", "~", ""}, {"srv", "/x", "/x"},
	} {
		if got, err := folder(c.machine, c.in); err != nil || got != c.want {
			t.Errorf("%+v: %q %v", c, got, err)
		}
	}
	if _, err := folder("srv", "~/a"); err == nil {
		t.Error("relative path accepted on another machine")
	}
}

// When the session disappears, typing must not go to the next one.
func TestVanishedSessionLosesKeyboard(t *testing.T) {
	m := loaded(3)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 10})
	scr := term.New(10, 5, func([]byte) {})
	defer scr.Close()
	m.live = &live{address: "t0", screen: scr}
	m.router.Focus()
	s := m.snap
	s.Terminals = s.Terminals[1:]
	m.Update(updateMsg{Snap: s})
	if m.selected != "t1" || m.router.Focused() {
		t.Error(m.selected, m.router.Focused())
	}
	if press(m, "n"); m.mode != browsing {
		t.Error("key meant for the lost session taken for a shortcut")
	}
}

func TestThemeMenu(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := loaded(1)
	press(m, "t", "down", "down")
	if m.theme != "gruvbox-light" {
		t.Error(m.theme)
	}
	if press(m, "esc"); m.theme != theme.Default {
		t.Error("cancel must bring back the previous theme:", m.theme)
	}
	press(m, "t", "down", "enter")
	if n, err := theme.Load(); n != "gruvbox-dark" || err != nil || m.mode != browsing {
		t.Error(n, err)
	}
}
