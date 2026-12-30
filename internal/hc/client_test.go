package hc

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake is a minimal core on a real socket.
type fake struct {
	mu      sync.Mutex
	calls   []string
	title   string
	methods string
	subs    chan net.Conn
}

const allMethods = `"terminal.list","terminal.attach","terminal.run","terminal.label","doc.get","events.subscribe"`

func start(t *testing.T) (*fake, *Client) {
	t.Helper()
	f := &fake{title: "one", methods: allMethods, subs: make(chan net.Conn, 8)}
	sock := filepath.Join(t.TempDir(), "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f, &Client{Socket: sock}
}

func (f *fake) serve(c net.Conn) {
	sc := bufio.NewScanner(c)
	for sc.Scan() {
		var m struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		json.Unmarshal(sc.Bytes(), &m)
		f.mu.Lock()
		f.calls = append(f.calls, m.Method+string(m.Params))
		title, methods := f.title, f.methods
		f.mu.Unlock()
		res := "{}"
		switch m.Method {
		case "hello":
			res = `{"version":"0.1.23","core":{"name":"pc"},"methods":[` + methods + `]}`
		case "terminal.list":
			res = fmt.Sprintf(`{"terminals":[{"address":"t1","name":null,"parent":null,"state":"live","title":%q,"future":[1]}],"machines":[{"name":"srv","state":"connected"},{"name":"off","state":"unreachable"}]}`, title)
		case "doc.get":
			if strings.Contains(string(m.Params), "srv") {
				fmt.Fprintln(c, `{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"no","data":{"kind":"x","hint":"help"}}}`)
				continue
			}
			res = `{"value":null,"version":0}`
		}
		fmt.Fprintf(c, "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":%s}\n", res)
		if m.Method == "events.subscribe" {
			f.subs <- c
		}
	}
}

func (f *fake) set(title string) { f.mu.Lock(); f.title = title; f.mu.Unlock() }

func wait[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("nothing received")
		panic("")
	}
}

func TestWatch(t *testing.T) {
	f, c := start(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan Update)
	go c.Watch(ctx, out)

	u := wait(t, out)
	if u.Err != nil || u.Snap.Core != "pc" || len(u.Snap.Terminals) != 1 {
		t.Fatalf("%+v", u)
	}
	sub := wait(t, f.subs)
	for i, ev := range []string{
		`{"jsonrpc":"2.0","method":"event","params":{"type":"title"}}`,
		`{"jsonrpc":"2.0","method":"missed","params":{"seq":9,"terminals":[]}}`,
	} {
		want := fmt.Sprint("title ", i)
		f.set(want)
		fmt.Fprintln(sub, ev)
		if u = wait(t, out); u.Err != nil || u.Snap.Terminals[0].Title != want {
			t.Fatalf("%s: %+v", ev, u)
		}
	}
	// Cut off: the error is reported, then watching resumes.
	sub.Close()
	if u = wait(t, out); u.Err == nil {
		t.Fatal("cut not reported")
	}
	if u = wait(t, out); u.Err != nil {
		t.Fatal(u.Err)
	}
}

func TestErrors(t *testing.T) {
	f, c := start(t)
	ctx := context.Background()
	err := c.Call(ctx, "doc.get", map[string]any{"on": "srv"}, nil)
	if err == nil || err.Error() != "no (help)" {
		t.Error(err)
	}
	f.mu.Lock()
	f.methods = `"terminal.list"`
	f.mu.Unlock()
	if _, err := c.Hello(ctx); err == nil || !strings.Contains(err.Error(), "hc update") {
		t.Error(err)
	}
	if _, err := (&Client{Socket: "/no/where"}).Hello(ctx); err == nil || !strings.Contains(err.Error(), "hc server start") {
		t.Error(err)
	}
}

func TestAssign(t *testing.T) {
	f, c := start(t)
	for _, space := range []string{"sp1", ""} {
		if err := c.Assign(context.Background(), "srv/t1", space); err != nil {
			t.Fatal(err)
		}
	}
	for i, call := range f.calls {
		var p struct {
			Terminal string
			Labels   map[string]string
		}
		json.Unmarshal([]byte(strings.TrimPrefix(call, "terminal.label")), &p)
		sp := p.Labels["herdr.space"]
		if p.Terminal != "srv/t1" || len(p.Labels["herdr.tab"]) != 34 || (i == 0 && sp != "sp1") || (i == 1 && len(sp) != 34) {
			t.Error(call)
		}
	}
}
