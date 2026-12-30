package term

import (
	"bytes"
	"strconv"
	"unicode/utf8"
)

// repeater replaces the REP command (CSI n b, "repeat the last character") with
// the characters themselves. cvt only remembers the last ASCII character: after
// "8" then "─", it would repeat "8" instead of drawing a line.
type repeater struct {
	last     []byte // last character shown
	held     []byte // sequence split between two chunks
	inString bool   // inside an OSC, DCS, APC, PM or SOS
}

const (
	maxRepeat = 4096 // wider than any screen
	maxHeld   = 256
)

// filter returns p with its repetitions written out.
func (r *repeater) filter(p []byte) []byte {
	if len(r.held) > 0 {
		p = append(r.held, p...)
		r.held = nil
	}
	var out []byte
	start := 0 // start of what is not yet copied to out
	hold := func(i int) []byte {
		if len(p)-i > maxHeld {
			return append(out, p[start:]...)
		}
		r.held = bytes.Clone(p[i:])
		return append(out, p[start:i]...)
	}
	for i := 0; i < len(p); {
		c := p[i]
		if r.inString {
			switch c {
			case 0x07, 0x18, 0x1a: // BEL, CAN, SUB
				r.inString = false
			case 0x1b: // ESC \ or a new sequence
				r.inString = false
				continue
			}
			i++
			continue
		}
		switch {
		case c == 0x1b:
			if i+1 == len(p) {
				return hold(i)
			}
			switch p[i+1] {
			case ']', 'P', '_', '^', 'X':
				r.inString = true
				i += 2
			case '[':
				end := i + 2
				for end < len(p) && p[end] >= 0x20 && p[end] < 0x40 {
					end++
				}
				if end == len(p) {
					return hold(i)
				}
				if n, ok := count(p[i+2 : end]); ok && p[end] == 'b' {
					out = append(out, p[start:i]...)
					out = append(out, bytes.Repeat(r.last, n)...)
					start = end + 1
				}
				if p[end] >= 0x40 && p[end] < 0x7f {
					end++
				}
				i = end
			default: // ESC ( 0 and others: intermediate bytes, then a final one
				end := i + 1
				for end < len(p) && p[end] >= 0x20 && p[end] < 0x30 {
					end++
				}
				if end == len(p) {
					return hold(i)
				}
				if p[end] >= 0x30 && p[end] < 0x7f {
					end++
				}
				i = end
			}
		case c < 0x20 || c == 0x7f:
			i++
		case c < utf8.RuneSelf:
			r.last = append(r.last[:0], c)
			i++
		default:
			if !utf8.FullRune(p[i:]) {
				return hold(i)
			}
			_, n := utf8.DecodeRune(p[i:])
			r.last = append(r.last[:0], p[i:i+n]...)
			i += n
		}
	}
	if start == 0 {
		return p
	}
	return append(out, p[start:]...)
}

// count reads the number of repetitions: 1 when missing or zero.
func count(b []byte) (int, bool) {
	if len(b) == 0 {
		return 1, true
	}
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(string(b))
	if err != nil {
		n = maxRepeat
	}
	return min(max(n, 1), maxRepeat), true
}
