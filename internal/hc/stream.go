package hc

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"time"
)

// Frame kinds of the "framed" mode.
const (
	frameData = iota
	frameCredit
	frameClose
	frameResize
	frameFocus
	frameFacts
	frameAutomatic
)

const maxFrame = 16 << 20

// Display describes the colours of the user's terminal (#rrggbb).
type Display struct {
	Fg string `json:"fg,omitempty"`
	Bg string `json:"bg,omitempty"`
}

// AttachOptions chooses between watching and taking control.
type AttachOptions struct {
	Address    string
	Cols, Rows int
	// Control takes over the session and gives it this size. Otherwise we only
	// watch: nothing changes for the other screens.
	Control bool
	History int
	Display Display
}

// Stream is the live stream of a session.
type Stream struct {
	conn    *conn
	channel uint32
	auto    bool
	control bool
	wmu     sync.Mutex
}

func (s *Stream) write(channel uint32, kind byte, payload []byte) error {
	b := make([]byte, 9, 9+len(payload))
	binary.LittleEndian.PutUint32(b, channel)
	b[4] = kind
	binary.LittleEndian.PutUint32(b[5:], uint32(len(payload)))
	s.wmu.Lock()
	defer s.wmu.Unlock()
	s.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := s.conn.Write(append(b, payload...))
	return err
}

func readFrame(r *bufio.Reader) (channel uint32, kind byte, payload []byte, err error) {
	var h [9]byte
	if _, err = io.ReadFull(r, h[:]); err != nil {
		return
	}
	n := binary.LittleEndian.Uint32(h[5:])
	if n > maxFrame {
		return 0, 0, nil, fmt.Errorf("frame of %d bytes", n)
	}
	payload = make([]byte, n)
	_, err = io.ReadFull(r, payload)
	return binary.LittleEndian.Uint32(h[:]), h[4], payload, err
}

// Attach opens the stream of a session. ctx only bounds the opening.
func (c *Client) Attach(ctx context.Context, o AttachOptions) (*Stream, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	cn, err := c.dial(ctx)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { cn.Close() })
	s, err := attach(cn, o)
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		cn.Close()
		return nil, err
	}
	return s, nil
}

func attach(cn *conn, o AttachOptions) (*Stream, error) {
	var hello struct {
		Features []string `json:"features"`
	}
	if err := cn.request("hello", map[string]any{"framed": true}); err != nil {
		return nil, err
	}
	if err := cn.reply(&hello); err != nil {
		return nil, err
	}
	s := &Stream{conn: cn, control: o.Control}
	p := map[string]any{
		"terminal": o.Address, "cols": o.Cols, "rows": o.Rows, "history": o.History,
		"observe": !o.Control, "resize_notifications": !o.Control, "display": o.Display,
	}
	// Keeps a session from being shown inside itself.
	if self := os.Getenv("HC_TERMINAL_ID"); self != "" {
		p["caller"] = self
	}
	b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "terminal.attach", "params": p})
	if err != nil {
		return nil, err
	}
	if err := s.write(0, frameData, b); err != nil {
		return nil, err
	}
	for {
		ch, kind, payload, err := readFrame(cn.r)
		if err != nil {
			return nil, err
		}
		if ch != 0 || kind != frameData {
			continue
		}
		var m message
		if err := json.Unmarshal(payload, &m); err != nil {
			return nil, err
		}
		if m.Error != nil {
			return nil, m.Error
		}
		if m.ID == nil {
			continue
		}
		var r struct {
			Channel uint32 `json:"channel"`
			Auto    bool   `json:"automatic_input"`
		}
		if err := json.Unmarshal(m.Result, &r); err != nil {
			return nil, err
		}
		s.channel, s.auto = r.Channel, r.Auto && slices.Contains(hello.Features, "automatic_input")
		return s, nil
	}
}

// Run delivers the stream until it ends and returns the reason given by the core
// ("exited", "killed"...), or an error when the connection is cut.
func (s *Stream) Run(data func([]byte), resize func(cols, rows int)) (string, error) {
	defer s.conn.Close()
	for {
		ch, kind, payload, err := readFrame(s.conn.r)
		if err != nil {
			return "", err
		}
		if ch != s.channel {
			continue
		}
		switch kind {
		case frameData:
			data(payload)
			// Give the credit back once the bytes are shown.
			var n [4]byte
			binary.LittleEndian.PutUint32(n[:], uint32(len(payload)))
			if err := s.write(s.channel, frameCredit, n[:]); err != nil {
				return "", err
			}
		case frameResize:
			if len(payload) >= 4 {
				resize(int(binary.LittleEndian.Uint16(payload)), int(binary.LittleEndian.Uint16(payload[2:])))
			}
		case frameClose:
			var r struct {
				Reason string `json:"reason"`
			}
			json.Unmarshal(payload, &r) // empty when we are the ones closing
			return r.Reason, nil
		}
	}
}

// Input sends what the user types.
func (s *Stream) Input(p []byte) error {
	if !s.control {
		return errors.New("read-only session")
	}
	return s.write(s.channel, frameData, p)
}

// Reply sends an automatic answer of the terminal, which is not a keystroke.
func (s *Stream) Reply(p []byte) error {
	if !s.control {
		return nil
	}
	kind := byte(frameData)
	if s.auto {
		kind = frameAutomatic
	}
	return s.write(s.channel, kind, p)
}

// Close detaches; the session goes on.
func (s *Stream) Close() { s.conn.Close() }
