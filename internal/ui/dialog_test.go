package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/brvier/hc-deck/internal/model"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// The dialog is centred, and what is behind stays in place around it.
func TestOverlay(t *testing.T) {
	lines := []string{"0123456789", "\x1b[31m日本語日本\x1b[m", "0123456789"}
	overlay(lines, []string{"[ab]"}, 10)
	if got := ansi.Strip(lines[1]); got != "日 [ab] 本" {
		t.Errorf("%q", got)
	}
	if lines[0] != "0123456789" || lines[2] != "0123456789" {
		t.Error(lines)
	}
}

func TestDialogOverList(t *testing.T) {
	m := loaded(3)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	for key, title := range map[string]string{"t": "─ Theme ─", "a": "─ Assign t0 to ─", "n": "─ New session ─"} {
		press(m, key)
		v := ansi.Strip(m.View())
		if !strings.Contains(v, title) || !strings.Contains(v, "t2") {
			t.Errorf("%s:\n%s", key, v)
		}
		press(m, "esc")
	}
}

// Every blank of the dialog has a background, empty fields included.
func TestDialogHasNoHole(t *testing.T) {
	before := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(before)
	m := loaded(1)
	m.setTheme("nord")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	press(m, "n")
	m.form[0].SetValue("")
	for _, l := range m.dialog(29) {
		if strings.Contains(l, "\x1b[0m ") {
			t.Errorf("%q", l)
		}
	}
}

// A choice out of the room available scrolls into view.
func TestMenuScrolls(t *testing.T) {
	m := loaded(1)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 8})
	press(m, "t", "down", "down", "down", "down", "down")
	if v := m.View(); !strings.Contains(v, m.theme) || !strings.Contains(v, "╰") {
		t.Error(m.theme, ansi.Strip(v))
	}
}

func TestCompleteFolder(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"alpha-one/deep", "alpha-two", "beta", ".hidden"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
	}
	os.WriteFile(filepath.Join(root, "bfile"), nil, 0o644)
	os.Symlink(filepath.Join(root, "beta"), filepath.Join(root, "link"))

	m := loaded(1)
	press(m, "n")
	// tab types what comes before, then completes; listings are answered at once.
	tab := func(typed string) string {
		m.form[0].SetValue(typed)
		m.completing = false
		cmd := m.lookup()
		m.Update(tea.KeyMsg{Type: tea.KeyTab})
		if cmd != nil {
			m.Update(cmd())
		}
		return m.form[0].Value()
	}
	for in, want := range map[string]string{
		"/":          "/",
		"/a":         "/alpha-",
		"/alpha-o":   "/alpha-one/",
		"/alpha-one": "/alpha-one/",
		"/b":         "/beta/",
		"/l":         "/link/",
		"/.":         "/.hidden/",
		"/zzz":       "/zzz",
		"/zzz/a":     "/zzz/a",
	} {
		if got := tab(root + in); got != root+want {
			t.Errorf("%s: %s", in, got)
		}
	}
	tab(root + "/")
	if got := m.matching(); !slices.Equal(got, []string{"alpha-one", "alpha-two", "beta", "link"}) {
		t.Error(got)
	}
}

// On another machine, the home folder is written in full.
func TestCompleteRemoteFolder(t *testing.T) {
	m := loaded(1)
	press(m, "n")
	m.formMachine = slices.IndexFunc(m.machines, func(mc model.Machine) bool { return mc.Name == "srv" })
	m.form[0].SetValue("~/pr")
	m.lookup()
	press(m, "tab")
	m.Update(foldersMsg{machine: "srv", dir: "/old/", ready: true, names: []string{"prune"}}) // late answer
	m.Update(foldersMsg{machine: "srv", dir: "~/", ready: true, path: "/home/me", names: []string{"projects", "tmp"}})
	if got := m.form[0].Value(); got != "/home/me/projects/" {
		t.Error(got)
	}
	if got, err := folder("srv", "/home/me/projects/"); got != "/home/me/projects" || err != nil {
		t.Error(got, err)
	}
}
