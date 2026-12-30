// Package term shows a session in a pane and sends it the keyboard.
package term

import (
	"bytes"
	"fmt"
	"image/color"
	"strings"
	"sync"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Screen is the screen of a session, kept up to date by its stream.
type Screen struct {
	mu     sync.Mutex
	emu    *cvt.Emulator
	repeat repeater
	modes  map[ansi.Mode]bool
	kitty  [2][]int // Kitty keyboard protocol, one stack per screen
	scroll int      // lines scrolled back into the history

	// Clipboard receives the copies requested by the program (OSC 52).
	Clipboard func(osc string)
}

// New creates a screen. reply receives the terminal's automatic answers.
func New(cols, rows int, reply func([]byte)) *Screen {
	s := &Screen{emu: cvt.NewEmulator(max(1, cols), max(1, rows)), modes: map[ansi.Mode]bool{}}
	s.kitty = [2][]int{{0}, {0}}
	s.emu.SetCallbacks(cvt.Callbacks{
		EnableMode:  func(m ansi.Mode) { s.modes[m] = true },
		DisableMode: func(m ansi.Mode) { s.modes[m] = false },
	})
	s.emu.RegisterCsiHandler(ansi.Command('>', 0, 'u'), func(p ansi.Params) bool {
		k := s.stack()
		if len(*k) < 32 {
			*k = append(*k, param(p, 0, 0))
		}
		return true
	})
	s.emu.RegisterCsiHandler(ansi.Command('<', 0, 'u'), func(p ansi.Params) bool {
		k := s.stack()
		*k = (*k)[:max(1, len(*k)-max(1, param(p, 0, 1)))]
		return true
	})
	s.emu.RegisterCsiHandler(ansi.Command('=', 0, 'u'), func(p ansi.Params) bool {
		k := s.stack()
		top, f := &(*k)[len(*k)-1], param(p, 0, 0)
		switch param(p, 1, 1) {
		case 1:
			*top = f
		case 2:
			*top |= f
		case 3:
			*top &^= f
		}
		return true
	})
	s.emu.RegisterOscHandler(52, func(data []byte) bool {
		// Copying is fine; reading the user's clipboard never is.
		f := bytes.SplitN(data, []byte(";"), 3)
		if len(f) == 3 && s.Clipboard != nil && isBase64(f[2]) {
			s.Clipboard("\x1b]52;c;" + string(f[2]) + "\x07")
		}
		return true
	})
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := s.emu.Read(buf)
			if n > 0 {
				reply(bytes.Clone(buf[:n]))
			}
			if err != nil {
				return
			}
		}
	}()
	return s
}

func isBase64(b []byte) bool {
	for _, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '=') {
			return false
		}
	}
	return len(b) > 0
}

func param(p ansi.Params, i, def int) int {
	if i >= len(p) {
		return def
	}
	return p[i].Param(def)
}

func (s *Screen) stack() *[]int {
	if s.emu.IsAltScreen() {
		return &s.kitty[1]
	}
	return &s.kitty[0]
}

// Write shows the program's output.
func (s *Screen) Write(p []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before := s.emu.ScrollbackLen()
	s.emu.Write(s.repeat.filter(p))
	if s.scroll > 0 { // keep what the user is reading in place
		s.scroll = min(s.scroll+max(0, s.emu.ScrollbackLen()-before), s.emu.ScrollbackLen())
	}
}

// Resize follows the size of a session that is only watched.
func (s *Screen) Resize(cols, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emu.Resize(max(1, cols), max(1, rows))
}

// Close stops the emulator.
func (s *Screen) Close() { s.emu.Close() }

// Scroll goes up (n > 0) or down in the history; 0 returns to the bottom.
func (s *Screen) Scroll(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n == 0 || s.emu.IsAltScreen() {
		s.scroll = 0
		return
	}
	s.scroll = max(0, min(s.scroll+n, s.emu.ScrollbackLen()))
}

// Scrolled tells how many lines up the view is.
func (s *Screen) Scrolled() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scroll
}

// KeyboardFlags returns the keyboard protocol requested by the program.
func (s *Screen) KeyboardFlags() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := *s.stack()
	return k[len(k)-1]
}

func (s *Screen) mode(m ansi.Mode) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.modes[m]
}

// AppCursor tells whether the program expects arrows in their SS3 form.
func (s *Screen) AppCursor() bool { return s.mode(ansi.ModeCursorKeys) }

// BracketedPaste tells whether the program wants to recognise a paste.
func (s *Screen) BracketedPaste() bool { return s.mode(ansi.ModeBracketedPaste) }

// Mouse encodes a mouse event for the program. It returns nil when the program
// does not use it; the wheel then reads the history.
func (s *Screen) Mouse(button, x, y int, release bool) []byte {
	s.mu.Lock()
	normal, drag, any := s.modes[ansi.ModeMouseNormal], s.modes[ansi.ModeMouseButtonEvent], s.modes[ansi.ModeMouseAnyEvent]
	sgr, alt, app := s.modes[ansi.ModeMouseExtSgr], s.emu.IsAltScreen(), s.modes[ansi.ModeCursorKeys]
	scrolled := s.scroll > 0
	s.mu.Unlock()
	motion, wheel := button&32 != 0, button&64 != 0
	if !(normal || drag || any) || scrolled {
		if !wheel {
			return nil
		}
		up := button&1 == 0
		if alt {
			key := "\x1b[B"
			if up {
				key = "\x1b[A"
			}
			if app {
				key = strings.Replace(key, "[", "O", 1)
			}
			return []byte(strings.Repeat(key, 3))
		}
		if up {
			s.Scroll(3)
		} else {
			s.scrollDown(3)
		}
		return nil
	}
	if motion && !drag && !any {
		return nil
	}
	if sgr {
		end := 'M'
		if release {
			end = 'm'
		}
		return fmt.Appendf(nil, "\x1b[<%d;%d;%d%c", button, x+1, y+1, end)
	}
	if release {
		button = button&^3 | 3
	}
	if x > 222 || y > 222 {
		return nil // out of reach of the old encoding
	}
	return []byte{0x1b, '[', 'M', byte(button + 32), byte(x + 33), byte(y + 33)}
}

func (s *Screen) scrollDown(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scroll = max(0, s.scroll-n)
}

// Palette replaces the terminal's colours in the content of a session.
type Palette struct {
	fg, bg color.Color
	ansi   [16]color.Color
}

// NewPalette reads #rrggbb colours.
func NewPalette(fg, bg string, base [16]string) *Palette {
	p := &Palette{fg: ansi.XParseColor(fg), bg: ansi.XParseColor(bg)}
	for i, c := range base {
		p.ansi[i] = ansi.XParseColor(c)
	}
	return p
}

// of translates a colour; those a program gives as RGB are kept.
func (p *Palette) of(c, def color.Color) color.Color {
	switch c := c.(type) {
	case nil:
		return def
	case ansi.BasicColor:
		if int(c) < len(p.ansi) {
			return p.ansi[c]
		}
	case ansi.IndexedColor:
		if int(c) < len(p.ansi) {
			return p.ansi[c]
		}
	}
	return c
}

// View returns a window of w by h. A larger screen is shown from the bottom,
// where the prompt and the last answer are. Without a palette, the colours
// stay those of the terminal.
func (s *Screen) View(w, h int, cursor bool, p *Palette) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	gw, gh := s.emu.Width(), s.emu.Height()
	back := 0
	if !s.emu.IsAltScreen() {
		back = s.emu.ScrollbackLen()
	}
	cur := s.emu.CursorPosition()
	top := 0
	if gh > h {
		last := cur.Y
		for y := gh - 1; y > last; y-- {
			if !s.blank(y, gw) {
				last = y
			}
		}
		top = max(0, last-h+1)
	}
	first := back + top - min(s.scroll, back)
	cursor = cursor && s.scroll == 0 && !s.emu.CursorHidden()

	out := make([]string, 0, h)
	for i := range h {
		row := max(0, first) + i
		line := make(uv.Line, 0, w)
		for x := range w {
			cell := uv.EmptyCell
			var c *uv.Cell
			switch {
			case x >= gw || row >= back+gh:
			case row < back:
				c = s.emu.ScrollbackCellAt(x, row)
			default:
				c = s.emu.CellAt(x, row-back)
			}
			if c != nil {
				cell = *c
			}
			if p != nil {
				cell.Style.Fg, cell.Style.Bg = p.of(cell.Style.Fg, p.fg), p.of(cell.Style.Bg, p.bg)
				if cell.Style.UnderlineColor != nil {
					cell.Style.UnderlineColor = p.of(cell.Style.UnderlineColor, nil)
				}
			}
			if cursor && row-back == cur.Y && x == min(cur.X, gw-1) {
				cell.Style.Attrs ^= uv.AttrReverse
				if cell.Content == "" {
					cell.Content, cell.Width = " ", 1
				}
			}
			if x+cell.Width > w { // wide character cut by the edge
				cell.Content, cell.Width = " ", 1
			}
			// A link could lead anywhere: keep its text only.
			cell.Link = uv.Link{}
			line = append(line, cell)
		}
		text := line.Render()
		if ansi.StringWidth(text) > w { // widths counted differently (emoji)
			text = ansi.Truncate(text, w, "")
		}
		out = append(out, text+"\x1b[m")
	}
	return out
}

func (s *Screen) blank(y, w int) bool {
	for x := range w {
		if c := s.emu.CellAt(x, y); c != nil && strings.TrimSpace(c.Content) != "" {
			return false
		}
	}
	return true
}
