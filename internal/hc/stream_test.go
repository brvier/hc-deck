package hc

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"testing"
)

func frame(ch uint32, kind byte, p string) []byte {
	b := binary.LittleEndian.AppendUint32(nil, ch)
	b = binary.LittleEndian.AppendUint32(append(b, kind), uint32(len(p)))
	return append(b, p...)
}

func TestStream(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	got := make(chan string, 16)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		r := bufio.NewReader(c)
		r.ReadString('\n')
		fmt.Fprintln(c, `{"jsonrpc":"2.0","id":1,"result":{"features":["framed","automatic_input"]}}`)
		_, _, p, _ := readFrame(r)
		var m struct {
			Params struct {
				Terminal string
				Observe  bool
				Cols     int
			}
		}
		json.Unmarshal(p, &m)
		got <- fmt.Sprint(m.Params)
		c.Write(frame(0, frameData, `{"jsonrpc":"2.0","id":1,"result":{"channel":7,"automatic_input":true}}`))
		c.Write(frame(7, frameResize, "\x50\x00\x18\x00"))
		c.Write(frame(9, frameData, "other channel"))
		c.Write(frame(7, frameData, "hello"))
		for range 3 { // credit, keystroke, answer
			ch, kind, p, err := readFrame(r)
			if err != nil {
				got <- err.Error()
				return
			}
			got <- fmt.Sprintf("%d %d %q", ch, kind, p)
		}
		c.Write(frame(7, frameClose, `{"reason":"exited"}`))
	}()
	s, err := (&Client{Socket: sock}).Attach(context.Background(), AttachOptions{Address: "t1", Cols: 80, Rows: 24, Control: true})
	if err != nil {
		t.Fatal(err)
	}
	if v := wait(t, got); v != "{t1 false 80}" {
		t.Error(v)
	}
	var size string
	reason, err := s.Run(func(b []byte) {
		got <- string(b)
		s.Input([]byte("ls"))
		s.Reply([]byte("R"))
	}, func(c, r int) { size = fmt.Sprint(c, "x", r) })
	if reason != "exited" || err != nil || size != "80x24" {
		t.Error(reason, err, size)
	}
	seen := map[string]bool{}
	for range 4 {
		seen[wait(t, got)] = true
	}
	for _, w := range []string{"hello", `7 0 "ls"`, `7 6 "R"`, `7 1 "\x05\x00\x00\x00"`} {
		if !seen[w] {
			t.Errorf("missing %s in %v", w, seen)
		}
	}
}
