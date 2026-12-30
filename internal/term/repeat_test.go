package term

import "testing"

func TestRepeat(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"8─\x1b[4b", "8─────"}, // the bug seen in Claude Code and OpenCode
		{"=\x1b[31m▀\x1b[1;32m\x1b[2b=", "=\x1b[31m▀\x1b[1;32m▀▀="},
		{"a\x1b[b\x1b[0b", "aaa"},
		{"\x1b[3b", ""},
		{"日\x1b[2b", "日日日"},
		{"x\x1b]0;title─\x07\x1b[2b", "x\x1b]0;title─\x07xx"},
		{"x\x1b]0;t\x1b\\\x1b[2b", "x\x1b]0;t\x1b\\xx"},
		{"\x1b(0q\x1b[2b\x1b(B", "\x1b(0qqq\x1b(B"},
		{"a\x1b[?2b\x1b[1;2b\x1b[2 b\x1b[2B", "a\x1b[?2b\x1b[1;2b\x1b[2 b\x1b[2B"},
	} {
		var r repeater
		if got := string(r.filter([]byte(c.in))); got != c.want {
			t.Errorf("%q: %q instead of %q", c.in, got, c.want)
		}
		// Same result however the stream is split.
		r = repeater{}
		var got []byte
		for i := range len(c.in) {
			got = append(got, r.filter([]byte{c.in[i]})...)
		}
		if string(got) != c.want {
			t.Errorf("byte by byte, %q: %q instead of %q", c.in, got, c.want)
		}
	}
	s := New(8, 2, func([]byte) {})
	defer s.Close()
	s.Write([]byte("8\r─\x1b[9b"))
	if got := text(s, 8, 2); got[0] != "────────" || got[1] != "──" {
		t.Errorf("%q", got)
	}
}
