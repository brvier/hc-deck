package term

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"sync"
)

// Action is an hc-deck command typed from within a session.
type Action int

const (
	Leave Action = iota // back to the list
	Previous
	Next
)

// Target receives the keyboard and the mouse.
type Target interface {
	Key([]byte)
	Mouse(button, x, y int, release bool)
	Page(n int)
	AppCursor() bool
	BracketedPaste() bool
}

// Router shares the terminal between the list and the session. When the session
// has the keyboard it gets the bytes as they are: no key is lost or
// reinterpreted, except for the few shortcuts of hc-deck.
type Router struct {
	*os.File
	Act func(Action)

	mu         sync.Mutex
	focused    bool
	target     Target
	queue      []byte // typed while the session was opening
	held       []byte // start of a sequence split between two reads
	paste      bool
	x, y, w, h int
}

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
	maxQueue   = 64 << 10
)

// Read feeds the list; what goes to the session does not show up here.
func (r *Router) Read(p []byte) (int, error) {
	r.mu.Lock()
	room := len(p) - len(r.held)
	r.mu.Unlock()
	buf := make([]byte, max(1, room))
	n, err := r.File.Read(buf)
	if n <= 0 {
		return n, err
	}
	r.mu.Lock()
	if !r.focused {
		r.mu.Unlock()
		return copy(p, buf[:n]), err
	}
	rest, acts := r.feed(buf[:n])
	r.mu.Unlock()
	for _, a := range acts {
		r.Act(a)
	}
	return copy(p, rest), err
}

// Area places the session's pane, in terminal coordinates.
func (r *Router) Area(x, y, w, h int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.x, r.y, r.w, r.h = x, y, w, h
}

// Focus gives the keyboard to the session; keys typed before SetTarget wait.
func (r *Router) Focus() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.focused = true
}

// Blur gives the keyboard back to the list.
func (r *Router) Blur() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.blur()
}

func (r *Router) blur() {
	r.focused, r.target, r.queue, r.held, r.paste = false, nil, nil, nil, false
}

// Focused tells whether the session has the keyboard.
func (r *Router) Focused() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.focused
}

// SetTarget changes the session that gets the keyboard; nil puts keys on hold.
func (r *Router) SetTarget(t Target) {
	r.mu.Lock()
	if !r.focused {
		r.mu.Unlock()
		return
	}
	r.target = t
	var acts []Action
	if t != nil && len(r.queue) > 0 {
		q := r.queue
		r.queue = nil
		_, acts = r.feed(q)
	}
	r.mu.Unlock()
	for _, a := range acts {
		r.Act(a)
	}
}

// feed handles bytes meant for the session. It returns those that go back to
// the list, and the commands it recognised.
func (r *Router) feed(b []byte) (list []byte, acts []Action) {
	b = append(r.held, b...)
	r.held = nil
	var out []byte
	flush := func() {
		if len(out) == 0 {
			return
		}
		if r.target != nil {
			r.target.Key(out)
		} else if len(r.queue)+len(out) <= maxQueue {
			r.queue = append(r.queue, out...)
		}
		out = nil
	}
	leave := func(rest []byte) ([]byte, []Action) {
		flush()
		r.blur()
		return append(list, rest...), append(acts, Leave)
	}
	raw := r.target == nil // held as is, interpreted later
	for len(b) > 0 {
		if r.paste {
			i := bytes.Index(b, []byte(pasteEnd))
			if i < 0 {
				keep := partial(b, pasteEnd)
				out = append(out, b[:len(b)-keep]...)
				r.held = bytes.Clone(b[len(b)-keep:])
				break
			}
			out = append(out, b[:i]...)
			if raw || r.target.BracketedPaste() {
				out = append(out, pasteEnd...)
			}
			b, r.paste = b[i+len(pasteEnd):], false
			continue
		}
		if b[0] == 0x1c { // ctrl+\
			return leave(b[1:])
		}
		if len(b) < 3 || b[0] != 0x1b || b[1] != '[' {
			out = append(out, b[0])
			b = b[1:]
			continue
		}
		end := 2
		for end < len(b) && (b[end] < 0x40 || b[end] > 0x7e) {
			end++
		}
		if end == len(b) {
			if len(b) > 64 { // not a key
				out = append(out, b...)
			} else {
				r.held = bytes.Clone(b)
			}
			break
		}
		seq, rest := b[:end+1], b[end+1:]
		body, final := string(b[2:end]), b[end]
		b = rest
		if string(seq) == pasteStart {
			r.paste = true
			if raw || r.target.BracketedPaste() {
				out = append(out, seq...)
			}
			continue
		}
		if strings.HasPrefix(body, "<") && (final == 'M' || final == 'm') {
			btn, x, y, ok := mouse(body[1:])
			if !ok {
				continue
			}
			x, y = x-r.x, y-r.y
			if x >= 0 && x < r.w && y >= 0 && y < r.h {
				if !raw {
					flush()
					r.target.Mouse(btn, x, y, final == 'm')
				}
				continue
			}
			if btn&(32|64) == 0 && final == 'M' { // click in the list
				return leave(append(bytes.Clone(seq), rest...))
			}
			if btn&64 != 0 {
				list = append(list, seq...)
			}
			continue
		}
		code, mod, release := key(body)
		var act Action
		switch {
		case final == 'D' && mod == ctrl|alt, final == 'u' && code == '\\' && mod == ctrl, final == '~' && body == "27;5;92":
			if release {
				continue
			}
			return leave(rest)
		case final == 'A' && mod == alt:
			act = Previous
		case final == 'B' && mod == alt:
			act = Next
		case final == '~' && mod == shift && (code == 5 || code == 6):
			if !release && !raw {
				flush()
				r.target.Page(11 - 2*code) // 5: page up (+1), 6: page down (-1)
			}
			continue
		case body == "" && strings.IndexByte("ABCDHF", final) >= 0 && !raw && r.target.AppCursor():
			out = append(out, 0x1b, 'O', final)
			continue
		default:
			out = append(out, seq...)
			continue
		}
		if !release {
			flush()
			// The rest is for the next session: it waits for SetTarget.
			acts, r.target, raw = append(acts, act), nil, true
		}
	}
	flush()
	return list, acts
}

const (
	shift = 1
	alt   = 2
	ctrl  = 4
)

// key reads "code;modifiers:event", without the lock keys.
func key(body string) (code, mod int, release bool) {
	f := strings.Split(body, ";")
	code, _ = strconv.Atoi(strings.SplitN(f[0], ":", 2)[0])
	if len(f) > 1 {
		m := strings.SplitN(f[1], ":", 2)
		if n, err := strconv.Atoi(m[0]); err == nil && n > 0 {
			mod = (n - 1) &^ (64 | 128)
		}
		release = len(m) > 1 && m[1] == "3"
	}
	return
}

func mouse(body string) (button, x, y int, ok bool) {
	f := strings.Split(body, ";")
	if len(f) != 3 {
		return
	}
	var err [3]error
	button, err[0] = strconv.Atoi(f[0])
	x, err[1] = strconv.Atoi(f[1])
	y, err[2] = strconv.Atoi(f[2])
	return button, x - 1, y - 1, err == [3]error{}
}

// partial returns the length of the end of b that could start mark.
func partial(b []byte, mark string) int {
	for n := min(len(b), len(mark)-1); n > 0; n-- {
		if strings.HasPrefix(mark, string(b[len(b)-n:])) {
			return n
		}
	}
	return 0
}
