// Package model sorts sessions by machine and by space.
package model

import (
	"path"
	"strconv"
	"strings"
	"unicode"

	"github.com/brvier/hc-deck/internal/hc"
	"github.com/charmbracelet/x/ansi"
)

// Session is one line of the list.
type Session struct {
	Address string // full: "t5" or "machine/t5"
	Local   string // without the machine: "t5"
	Machine string // "" for this machine
	Program string
	State   string // empty when the program reports nothing
	Title   string
	Msg     string
	Cwd     string
	Turn    uint64
	Depth   int // 1 or more: started by the session above
	SpaceID string
}

// Space groups sessions; its ID is empty for "No space".
type Space struct {
	ID       string
	Name     string
	Sessions []Session
}

// Machine holds its spaces, "No space" last.
type Machine struct {
	Name   string // "" for this machine
	Title  string
	State  string // empty when all is well
	Spaces []Space
}

// Unassigned names the group of sessions without a space.
const Unassigned = "No space"

// Build sorts a snapshot. seen gives, by address, the last turn already seen here.
func Build(s hc.Snapshot, seen map[string]uint64) []Machine {
	machines := []Machine{{Title: Clean(s.Core)}}
	for _, m := range s.Machines {
		n := Machine{Name: m.Name, Title: Clean(m.Name)}
		if m.State != "connected" {
			n.State = Clean(m.State)
		}
		machines = append(machines, n)
	}
	known := map[string]bool{}
	for _, m := range machines {
		known[m.Name] = true
	}
	byMachine := map[string][]hc.Terminal{}
	for _, t := range s.Terminals {
		if t.State != "live" {
			continue
		}
		name, _ := split(t.Address)
		if !known[name] {
			known[name] = true
			machines = append(machines, Machine{Name: name, Title: Clean(name)})
		}
		byMachine[name] = append(byMachine[name], t)
	}
	for i := range machines {
		m := &machines[i]
		m.Spaces = spaces(m.Name, s.Docs[m.Name], byMachine[m.Name], seen)
	}
	return machines
}

func split(address string) (machine, local string) {
	if i := strings.LastIndexByte(address, '/'); i >= 0 {
		return address[:i], address[i+1:]
	}
	return "", address
}

func spaces(machine string, doc hc.AppDoc, terms []hc.Terminal, seen map[string]uint64) []Space {
	byLocal := map[string]hc.Terminal{}
	kids := map[string][]string{}
	for _, t := range terms {
		_, id := split(t.Address)
		byLocal[id] = t
	}

	home := map[string]string{} // terminal -> space
	order := map[string][]string{}
	var ids []string
	names := map[string]string{}
	addSpace := func(id string) {
		if _, ok := order[id]; !ok {
			order[id] = nil
			ids = append(ids, id)
		}
	}
	place := func(t, space string) {
		if _, live := byLocal[t]; !live || home[t] != "" {
			return
		}
		home[t] = space
		order[space] = append(order[space], t)
	}
	for _, sp := range doc.Spaces {
		if sp.ID == "" {
			continue
		}
		addSpace(sp.ID)
		names[sp.ID] = Clean(sp.Name)
		for _, tab := range sp.Tabs {
			for _, t := range tab.Root.Terminals() {
				_, id := split(t)
				place(id, sp.ID)
			}
		}
		if names[sp.ID] == "" && len(order[sp.ID]) == 0 && sp.Folder != "" {
			names[sp.ID] = Clean(path.Base(sp.Folder))
		}
	}
	// Assigned by label, but not yet picked up by the desktop app.
	for _, t := range terms {
		if id := t.Labels["herdr.space"]; id != "" {
			addSpace(id)
			_, local := split(t.Address)
			place(local, id)
		}
	}
	for _, t := range terms {
		_, id := split(t.Address)
		if home[id] != "" || t.Parent == "" {
			continue
		}
		pm, p := split(t.Parent)
		if _, live := byLocal[p]; live && p != id && (pm == "" || pm == machine) {
			kids[p] = append(kids[p], id)
		}
	}

	done := map[string]bool{}
	var walk func(id, space string, depth int) []Session
	walk = func(id, space string, depth int) []Session {
		if done[id] {
			return nil
		}
		done[id] = true
		out := []Session{session(machine, byLocal[id], space, depth, seen)}
		for _, k := range kids[id] {
			out = append(out, walk(k, space, depth+1)...)
		}
		return out
	}

	var out []Space
	for _, id := range ids {
		sp := Space{ID: id, Name: names[id]}
		for _, t := range order[id] {
			sp.Sessions = append(sp.Sessions, walk(t, id, 0)...)
		}
		if sp.Name == "" {
			sp.Name = derivedName(order[id], byLocal)
		}
		out = append(out, sp)
	}
	free := Space{Name: Unassigned}
	child := map[string]bool{}
	for _, ks := range kids {
		for _, k := range ks {
			child[k] = true
		}
	}
	// Roots first, then whatever a parent loop would leave out.
	for _, roots := range []bool{true, false} {
		for _, t := range terms {
			_, id := split(t.Address)
			if !roots || !child[id] {
				free.Sessions = append(free.Sessions, walk(id, "", 0)...)
			}
		}
	}
	if len(free.Sessions) > 0 {
		out = append(out, free)
	}
	return out
}

// derivedName names an unnamed space as the app does: from the "where" label
// ("space / tab"), else from the current folder of its first session.
func derivedName(ids []string, terms map[string]hc.Terminal) string {
	for _, id := range ids {
		w := terms[id].Labels["where"]
		if i := strings.LastIndex(w, " / "); i > 0 {
			return Clean(w[:i])
		}
	}
	for _, id := range ids {
		if d := cwd(terms[id]); d != "" {
			return Clean(path.Base(d))
		}
	}
	return "(unnamed)"
}

func cwd(t hc.Terminal) string {
	if t.Foreground != nil && t.Foreground.Cwd != "" {
		return t.Foreground.Cwd
	}
	return t.Cwd
}

func session(machine string, t hc.Terminal, space string, depth int, seen map[string]uint64) Session {
	_, local := split(t.Address)
	s := Session{
		Address: t.Address, Local: Clean(local), Machine: machine, Title: Clean(t.Title),
		Cwd: Clean(cwd(t)), Turn: t.Turn, Depth: depth, SpaceID: space,
	}
	switch {
	case t.Status != nil && t.Status.App != "":
		s.Program = Clean(t.Status.App)
	case t.Foreground != nil && t.Foreground.Name != "":
		s.Program = Clean(t.Foreground.Name)
	case len(t.Argv) > 0:
		s.Program = Clean(path.Base(t.Argv[0]))
	}
	if t.Name != "" {
		s.Program = Clean(t.Name) + " · " + s.Program
	}
	if t.Status != nil {
		s.State, s.Msg = Clean(t.Status.State), Clean(t.Status.Msg)
		if t.Status.Title != "" {
			s.Title = Clean(t.Status.Title)
		}
	}
	// "done" means "finished and not looked at yet". The app and the phone keep
	// the last turn seen in the herdr.seen label.
	if s.State == "done" {
		n, err := strconv.ParseUint(t.Labels["herdr.seen"], 10, 64)
		here, ok := seen[t.Address]
		if (err == nil && n >= t.Turn) || (ok && here >= t.Turn) {
			s.State = "idle"
		}
	}
	return s
}

// Clean makes text coming from a program safe to show on one line: no escape
// sequence, no control character, nothing that reverses the text direction.
func Clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' {
			return ' '
		}
		return r
	}, s)
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, ansi.Strip(s))
}
