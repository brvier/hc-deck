package term

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

type spy struct {
	keys       string
	events     []string
	app, brack bool
}

func (s *spy) Key(p []byte) { s.keys += string(p) }
func (s *spy) Mouse(b, x, y int, r bool) {
	s.events = append(s.events, fmt.Sprint(b, " ", x, " ", y, " ", r))
}
func (s *spy) Page(n int)           { s.events = append(s.events, fmt.Sprint("page ", n)) }
func (s *spy) AppCursor() bool      { return s.app }
func (s *spy) BracketedPaste() bool { return s.brack }

func router(t *testing.T, target Target) (*Router, func(...string) string, *[]Action) {
	t.Helper()
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pr.Close(); pw.Close() })
	var acts []Action
	r := &Router{File: pr, Act: func(a Action) { acts = append(acts, a) }}
	r.Area(30, 1, 50, 20)
	r.Focus()
	if target != nil {
		r.SetTarget(target)
	}
	return r, func(in ...string) string {
		var out string
		for _, s := range in {
			pw.WriteString(s)
			buf := make([]byte, 256)
			n, _ := r.Read(buf)
			out += string(buf[:n])
		}
		return out
	}, &acts
}

func TestRouterKeys(t *testing.T) {
	for _, c := range []struct {
		name       string
		in         []string
		app, brack bool
		keys, list string
		acts       []Action
	}{
		{name: "text, escape and controls", in: []string{"é日\x03\x1b", "\x1bb\r"}, keys: "é日\x03\x1b\x1bb\r"},
		{name: "ctrl+\\", in: []string{"ab\x1cq"}, keys: "ab", list: "q", acts: []Action{Leave}},
		{name: "ctrl+\\ Kitty", in: []string{"\x1b[92;5u"}, acts: []Action{Leave}},
		{name: "ctrl+alt+left, num lock", in: []string{"\x1b[1;135D"}, acts: []Action{Leave}},
		{name: "release ignored", in: []string{"\x1b[1;7:3D"}},
		{name: "shift+enter Kitty", in: []string{"\x1b[13;2u"}, keys: "\x1b[13;2u"},
		{name: "normal arrows", in: []string{"\x1b[A\x1b[1;5C"}, keys: "\x1b[A\x1b[1;5C"},
		{name: "application arrows", in: []string{"\x1b[A\x1b[1;5C"}, app: true, keys: "\x1bOA\x1b[1;5C"},
		{name: "split sequence", in: []string{"\x1b[1;", "5C"}, keys: "\x1b[1;5C"},
		{name: "plain paste", in: []string{"\x1b[200~a\x1cb\x1b[1;7D\x1b[20", "1~c"}, keys: "a\x1cb\x1b[1;7Dc"},
		{name: "bracketed paste", in: []string{"\x1b[200~a\nb\x1b[201~"}, brack: true, keys: "\x1b[200~a\nb\x1b[201~"},
	} {
		s := &spy{app: c.app, brack: c.brack}
		_, read, acts := router(t, s)
		if list := read(c.in...); s.keys != c.keys || list != c.list || !reflect.DeepEqual(*acts, c.acts) {
			t.Errorf("%s: keys %q, list %q, actions %v", c.name, s.keys, list, *acts)
		}
	}
}

func TestRouterMouse(t *testing.T) {
	s := &spy{}
	r, read, _ := router(t, s)
	if l := read("\x1b[<0;31;2M\x1b[<0;31;2m\x1b[<64;5;5M\x1b[5;2~"); l != "\x1b[<64;5;5M" {
		t.Errorf("list %q", l)
	}
	if want := []string{"0 0 0 false", "0 0 0 true", "page 1"}; !reflect.DeepEqual(s.events, want) {
		t.Error(s.events)
	}
	if l := read("\x1b[<0;5;5M"); l != "\x1b[<0;5;5M" || r.Focused() {
		t.Errorf("a click in the list must give it the keyboard back: %q", l)
	}
}

// What is typed while opening arrives afterwards, in the right session.
func TestRouterQueue(t *testing.T) {
	r, read, acts := router(t, nil)
	read("ls\x1b[A")
	a := &spy{app: true}
	r.SetTarget(a)
	if a.keys != "ls\x1bOA" {
		t.Errorf("%q", a.keys)
	}
	read("x\x1b[1;3By")
	b := &spy{}
	r.SetTarget(b)
	if a.keys != "ls\x1bOAx" || b.keys != "y" || !reflect.DeepEqual(*acts, []Action{Next}) {
		t.Errorf("%q %q %v", a.keys, b.keys, *acts)
	}
	r.Blur()
	r.Focus()
	c := &spy{}
	r.SetTarget(c)
	if c.keys != "" {
		t.Error("typed before leaving")
	}
}

func text(s *Screen, w, h int) []string {
	var out []string
	for _, l := range s.View(w, h, false, nil) {
		out = append(out, strings.TrimRight(ansi.Strip(l), " "))
	}
	return out
}

func TestScreen(t *testing.T) {
	replies := make(chan string, 4)
	s := New(10, 3, func(b []byte) { replies <- string(b) })
	defer s.Close()
	s.Write([]byte("1\r\n2\r\n3\r\n4\r\n5"))
	if got := text(s, 10, 3); !reflect.DeepEqual(got, []string{"3", "4", "5"}) {
		t.Error(got)
	}
	s.Scroll(1)
	s.Write([]byte("\r\n6")) // the view being read does not move
	if got := text(s, 10, 3); !reflect.DeepEqual(got, []string{"2", "3", "4"}) {
		t.Error(got)
	}
	s.Scroll(0)
	s.Resize(20, 8) // taller than the pane: show the useful bottom
	s.Write([]byte("\x1b[2J\x1b[H" + "a\r\nb\r\nc\r\nd 日本語 end"))
	got := text(s, 6, 2)
	if got[0] != "c" || !strings.HasPrefix(got[1], "d 日") || ansi.StringWidth(got[1]) > 6 {
		t.Errorf("%q", got)
	}
	s.Write([]byte("\x1b[6n"))
	select {
	case r := <-replies:
		if !strings.HasSuffix(r, "R") {
			t.Errorf("%q", r)
		}
	case <-time.After(2 * time.Second):
		t.Error("no automatic answer")
	}
}

func TestScreenKeyboardAndClipboard(t *testing.T) {
	s := New(10, 3, func([]byte) {})
	defer s.Close()
	var clip []string
	s.Clipboard = func(o string) { clip = append(clip, o) }
	check := func(in string, want int) {
		t.Helper()
		if s.Write([]byte(in)); s.KeyboardFlags() != want {
			t.Errorf("%q: %d", in, s.KeyboardFlags())
		}
	}
	check("\x1b[>1u", 1)
	check("\x1b[>5u", 5)
	check("\x1b[?1049h", 0) // each screen has its own
	check("\x1b[=3u", 3)
	check("\x1b[?1049l", 5)
	check("\x1b[<9u", 0)
	s.Write([]byte("\x1b]52;c;?\x07\x1b]52;c;aGk=\x07"))
	if !reflect.DeepEqual(clip, []string{"\x1b]52;c;aGk=\x07"}) {
		t.Errorf("%q", clip)
	}
}

func TestScreenMouse(t *testing.T) {
	s := New(10, 3, func([]byte) {})
	defer s.Close()
	if b := s.Mouse(0, 1, 1, false); b != nil {
		t.Errorf("%q", b)
	}
	s.Write([]byte("\x1b[?1049h"))
	if b := s.Mouse(64, 1, 1, false); string(b) != "\x1b[A\x1b[A\x1b[A" {
		t.Errorf("%q", b)
	}
	s.Write([]byte("\x1b[?1000h\x1b[?1006h"))
	if b := s.Mouse(0, 1, 2, true); string(b) != "\x1b[<0;2;3m" {
		t.Errorf("%q", b)
	}
	if b := s.Mouse(32, 1, 2, false); b != nil {
		t.Errorf("motion not requested: %q", b)
	}
}

func TestScreenPalette(t *testing.T) {
	s := New(6, 2, func([]byte) {})
	defer s.Close()
	s.Write([]byte("a\x1b[31mb\x1b[38;5;1mc\x1b[38;2;1;2;3md"))
	base := [16]string{}
	for i := range base {
		base[i] = "#101010"
	}
	base[1] = "#ea6962"
	v := s.View(8, 3, false, NewPalette("#d4be98", "#282828", base))
	for _, w := range []string{"38;2;212;190;152", "48;2;40;40;40", "38;2;234;105;98", "38;2;1;2;3"} {
		if !strings.Contains(v[0], w) {
			t.Errorf("missing %s in %q", w, v[0])
		}
	}
	for i, l := range v { // the background covers the whole pane, even past the screen
		if ansi.StringWidth(l) != 8 || !strings.Contains(l, "48;2;40;40;40") {
			t.Errorf("line %d: %q", i, l)
		}
	}
	if v := s.View(8, 1, false, nil); strings.Contains(v[0], "48;") {
		t.Errorf("without a palette: %q", v[0])
	}
}
