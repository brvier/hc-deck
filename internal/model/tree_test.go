package model

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/brvier/hc-deck/internal/hc"
)

func doc(t *testing.T, s string) hc.AppDoc {
	t.Helper()
	var d hc.AppDoc
	if err := json.Unmarshal([]byte(s), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func live(addr string, f func(*hc.Terminal)) hc.Terminal {
	t := hc.Terminal{Address: addr, State: "live", Argv: []string{"/bin/bash"}, Cwd: "/home/u"}
	if f != nil {
		f(&t)
	}
	return t
}

func dump(ms []Machine) string {
	var b strings.Builder
	for _, m := range ms {
		fmt.Fprintf(&b, "%s[%s]", m.Title, m.State)
		for _, sp := range m.Spaces {
			fmt.Fprintf(&b, " %s(", sp.Name)
			for i, s := range sp.Sessions {
				if i > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(strings.Repeat(">", s.Depth) + s.Local)
			}
			b.WriteByte(')')
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestBuild(t *testing.T) {
	s := hc.Snapshot{
		Core:     "pc",
		Machines: []hc.Machine{{Name: "srv", State: "connected"}, {Name: "off", State: "unreachable"}},
		Docs: map[string]hc.AppDoc{
			"": doc(t, `{"spaces":[
				{"id":"sp1","name":"","folder":"/x","tabs":[{"id":"tb1","root":{"children":[
					{"content":{"terminal":"t2"}},{"children":[{"content":{"terminal":"t1"}},{"content":{"mod":"files"}},{"content":"x"}]}]}}]},
				{"id":"sp2","name":"","folder":"/a/empty","tabs":[]}]}`),
			"srv": doc(t, `{"spaces":[{"id":"sp9","name":"api","tabs":[{"id":"tb","root":{"content":{"terminal":"t1"}}}]}]}`),
		},
		Terminals: []hc.Terminal{
			live("t1", nil),
			live("t2", func(t *hc.Terminal) { t.Labels = map[string]string{"where": "a / b / tab"} }),
			live("t3", nil),
			live("t4", func(t *hc.Terminal) { t.Parent = "t1" }),
			live("t5", func(t *hc.Terminal) { t.Parent = "t99" }),
			live("t6", func(t *hc.Terminal) { t.State = "finished" }),
			live("t7", func(t *hc.Terminal) { t.Labels = map[string]string{"herdr.space": "sp2"} }),
			live("t8", func(t *hc.Terminal) {
				t.Labels = map[string]string{"herdr.space": "spNew"}
				t.Foreground = &hc.Foreground{Name: "vim", Cwd: "/p/fresh"}
			}),
			live("srv/t1", nil),
			live("srv/t2", nil),
			live("srv/t3", func(t *hc.Terminal) { t.Parent = "srv/t2" }),
		},
	}
	want := `pc[] a / b(t2 t1 >t4) empty(t7) fresh(t8) No space(t3 t5)
srv[] api(t1) No space(t2 >t3)
off[unreachable]
`
	if got := dump(Build(s, nil)); got != want {
		t.Errorf("got:\n%swant:\n%s", got, want)
	}
}

// A parent loop must neither hang nor hide a session.
func TestCycle(t *testing.T) {
	s := hc.Snapshot{Core: "pc", Terminals: []hc.Terminal{
		live("t1", func(t *hc.Terminal) { t.Parent = "t2" }),
		live("t2", func(t *hc.Terminal) { t.Parent = "t1" }),
	}}
	if got := dump(Build(s, nil)); got != "pc[] No space(t1 >t2)\n" {
		t.Error(got)
	}
}

func TestDoneSeen(t *testing.T) {
	for _, c := range []struct {
		label string
		seen  map[string]uint64
		want  string
	}{
		{"", nil, "done"}, {"4", nil, "done"}, {"5", nil, "idle"}, {"abc", nil, "done"},
		{"", map[string]uint64{"t1": 5}, "idle"}, {"", map[string]uint64{"t1": 4}, "done"},
	} {
		s := hc.Snapshot{Terminals: []hc.Terminal{live("t1", func(t *hc.Terminal) {
			t.Turn, t.Status = 5, &hc.Status{State: "done"}
			t.Labels = map[string]string{"herdr.seen": c.label}
		})}}
		if got := Build(s, c.seen)[0].Spaces[0].Sessions[0].State; got != c.want {
			t.Errorf("%+v : %s", c, got)
		}
	}
}

func TestClean(t *testing.T) {
	in := "a\x1b[31mb\x1b]0;title\x07c\nd\te\x00\u202ef é"
	if got := Clean(in); got != "abc d ef é" {
		t.Errorf("%q", got)
	}
}
