package ui

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/brvier/hc-deck/internal/model"
	tea "github.com/charmbracelet/bubbletea"
)

// listing is the folders inside dir, as typed in the "new session" dialog.
type listing struct {
	machine, dir string
	ready        bool
	path         string // full path of dir, on another machine
	names        []string
	err          error
}

type foldersMsg listing

// splitFolder cuts what is typed into the folder to list and the start of a name.
func splitFolder(machine, typed string) (dir, start string) {
	if typed == "" || typed == "~" {
		return "~/", ""
	}
	i := strings.LastIndex(typed, "/")
	if i < 0 && machine != "" {
		return "~/", typed
	}
	return typed[:i+1], typed[i+1:]
}

func (m *Model) splitTyped() (machine, dir, start string) {
	machine = m.machines[min(m.formMachine, len(m.machines)-1)].Name
	dir, start = splitFolder(machine, m.form[0].Value())
	return machine, dir, start
}

// lookup lists the folder being typed, once: nothing to do while only the name
// after the last slash changes.
func (m *Model) lookup() tea.Cmd {
	machine, dir, _ := m.splitTyped()
	if dir == m.folders.dir && machine == m.folders.machine && (m.folders.ready || dir != "") {
		return nil
	}
	l := listing{machine: machine, dir: dir}
	m.folders = l
	c := m.client
	return func() tea.Msg {
		if machine == "" {
			l.names, l.err = localFolders(dir)
		} else {
			l.path, l.names, l.err = c.Folders(context.Background(), machine, strings.TrimPrefix(dir, "~/"))
		}
		// A name that cannot be shown as it is cannot be typed either.
		l.names = slices.DeleteFunc(l.names, func(n string) bool { return model.Clean(n) != n })
		slices.Sort(l.names)
		l.ready = true
		return foldersMsg(l)
	}
}

func localFolders(dir string) ([]string, error) {
	path := "."
	if dir != "" {
		var err error
		if path, err = folder("", dir); err != nil {
			return nil, err
		}
	}
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("no such folder")
	} else if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		ok := e.IsDir()
		if e.Type()&fs.ModeSymlink != 0 {
			st, err := os.Stat(filepath.Join(path, e.Name()))
			ok = err == nil && st.IsDir()
		}
		if ok {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// foldersMsg receives a listing, unless another one was asked for since.
func (m *Model) foldersMsg(l listing) tea.Cmd {
	if l.machine != m.folders.machine || l.dir != m.folders.dir {
		return nil
	}
	m.folders = l
	if m.completing && m.mode == creating {
		return m.complete()
	}
	return nil
}

// matching returns the folders that start with what is typed. Hidden ones only
// come after a dot.
func (m *Model) matching() []string {
	_, _, start := m.splitTyped()
	var out []string
	for _, n := range m.folders.names {
		if strings.HasPrefix(n, start) && (start != "" || !strings.HasPrefix(n, ".")) {
			out = append(out, n)
		}
	}
	return out
}

// complete extends the folder as far as there is no doubt, like a shell.
func (m *Model) complete() tea.Cmd {
	m.completing = !m.folders.ready
	names := m.matching()
	if m.completing || m.folders.err != nil {
		return nil
	}
	machine, base, start := m.splitTyped()
	if machine != "" && !strings.HasPrefix(base, "/") {
		// Only that machine knows its home folder: write it in full.
		base = strings.TrimSuffix(m.folders.path, "/") + "/"
	}
	switch len(names) {
	case 0:
		if start != "" {
			return nil
		}
	case 1:
		start = names[0] + "/"
	default:
		start = commonStart(names)
	}
	m.form[0].SetValue(base + start)
	m.form[0].CursorEnd()
	return m.lookup()
}

func commonStart(names []string) string {
	out := []rune(names[0])
	for _, n := range names[1:] {
		r := []rune(n)
		i := 0
		for i < len(out) && i < len(r) && out[i] == r[i] {
			i++
		}
		out = out[:i]
	}
	return string(out)
}
