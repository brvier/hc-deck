package hc

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	callTimeout = 10 * time.Second
	docName     = "herdr-app"
	maxMessage  = 64 << 20
)

// Client opens one connection per call, so that a slow machine never holds up
// the other calls.
type Client struct {
	Socket string
}

// RPCError is an error returned by the core.
type RPCError struct {
	Message string `json:"message"`
	Data    struct {
		Kind string `json:"kind"`
		Hint string `json:"hint"`
	} `json:"data"`
}

func (e *RPCError) Error() string {
	if e.Data.Hint != "" {
		return e.Message + " (" + e.Data.Hint + ")"
	}
	return e.Message
}

// SocketPath follows the rules of hc: HC_SOCKET, else the HC_SESSION session.
func SocketPath() string {
	if s := os.Getenv("HC_SOCKET"); s != "" {
		return s
	}
	session := os.Getenv("HC_SESSION")
	if session == "" {
		session = "default"
	}
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return filepath.Join(d, "herdr-core", session+".sock")
	}
	run := fmt.Sprintf("/run/user/%d/herdr-core", os.Getuid())
	if st, err := os.Stat(run); err == nil && st.IsDir() {
		return filepath.Join(run, session+".sock")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local/state/herdr-core", session, session+".sock")
}

type message struct {
	ID     *int            `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *RPCError       `json:"error"`
}

type conn struct {
	net.Conn
	r *bufio.Reader
}

func (c *Client) dial(ctx context.Context) (*conn, error) {
	var d net.Dialer
	n, err := d.DialContext(ctx, "unix", c.Socket)
	if err != nil {
		return nil, fmt.Errorf("cannot reach herdr-core, run \"hc server start\": %w", err)
	}
	return &conn{n, bufio.NewReader(n)}, nil
}

func (c *conn) request(method string, params any) error {
	b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return err
	}
	_, err = c.Write(append(b, '\n'))
	return err
}

func (c *conn) next() (message, error) {
	var m message
	var line []byte
	for {
		part, err := c.r.ReadSlice('\n')
		line = append(line, part...)
		if len(line) > maxMessage {
			return m, errors.New("message from herdr-core too long")
		}
		if err == nil {
			break
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			if errors.Is(err, io.EOF) {
				err = errors.New("connection closed by herdr-core")
			}
			return m, err
		}
	}
	return m, json.Unmarshal(line, &m)
}

func (c *conn) reply(out any) error {
	for {
		m, err := c.next()
		if err != nil {
			return err
		}
		if m.ID == nil && m.Error == nil {
			continue // notification
		}
		if m.Error != nil {
			return m.Error
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(m.Result, out)
	}
}

// Call makes a call and decodes its result into out.
func (c *Client) Call(ctx context.Context, method string, params, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	cn, err := c.dial(ctx)
	if err != nil {
		return err
	}
	defer cn.Close()
	stop := context.AfterFunc(ctx, func() { cn.Close() })
	defer stop()
	if err = cn.request(method, params); err == nil {
		err = cn.reply(out)
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%s: %w", method, ctx.Err())
	}
	return err
}

// Hello checks that the core can do everything hc-deck needs.
func (c *Client) Hello(ctx context.Context) (Hello, error) {
	var h Hello
	if err := c.Call(ctx, "hello", map[string]any{}, &h); err != nil {
		return h, err
	}
	for _, m := range []string{"terminal.list", "terminal.attach", "terminal.run", "terminal.label", "doc.get", "events.subscribe"} {
		if !slices.Contains(h.Methods, m) {
			return h, fmt.Errorf("hc %s does not know %s, run \"hc update\"", h.Version, m)
		}
	}
	return h, nil
}

func (c *Client) list(ctx context.Context, s *Snapshot) error {
	var r struct {
		Terminals []Terminal `json:"terminals"`
		Machines  []Machine  `json:"machines"`
	}
	if err := c.Call(ctx, "terminal.list", map[string]any{}, &r); err != nil {
		return err
	}
	s.Terminals, s.Machines = r.Terminals, r.Machines
	return nil
}

// docs reads the spaces of every connected machine, in parallel. A machine that
// does not answer keeps the spaces already known.
func (c *Client) docs(ctx context.Context, machines []Machine, old map[string]AppDoc) map[string]AppDoc {
	type result struct {
		name string
		doc  AppDoc
		err  error
	}
	names := []string{""}
	for _, m := range machines {
		if m.State == "connected" {
			names = append(names, m.Name)
		}
	}
	ch := make(chan result, len(names))
	for _, n := range names {
		go func() {
			p := map[string]any{"name": docName}
			if n != "" {
				p["on"] = n
			}
			var r struct {
				Value AppDoc `json:"value"`
			}
			ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			err := c.Call(ctx, "doc.get", p, &r)
			ch <- result{n, r.Value, err}
		}()
	}
	out := map[string]AppDoc{}
	for k, v := range old {
		out[k] = v
	}
	for range names {
		if r := <-ch; r.err == nil {
			out[r.name] = r.doc
		}
	}
	return out
}

// Snapshot reads the whole state at once.
func (c *Client) Snapshot(ctx context.Context) (Snapshot, error) {
	h, err := c.Hello(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{Core: h.Core.Name, Version: h.Version}
	if err := c.list(ctx, &s); err != nil {
		return s, err
	}
	s.Docs = c.docs(ctx, s.Machines, nil)
	return s, nil
}

// Run starts a session. An empty command starts the machine's shell.
func (c *Client) Run(ctx context.Context, machine, cwd, line string) (string, error) {
	p := map[string]any{}
	if machine != "" {
		p["on"] = machine
	}
	if cwd != "" {
		p["cwd"] = cwd
	}
	if line = strings.TrimSpace(line); line != "" {
		p["line"] = line
	}
	var t Terminal
	err := c.Call(ctx, "terminal.run", p, &t)
	return t.Address, err
}

// listScript prints the full path of a folder, then its content; the names of
// folders, links included, end with a slash.
const listScript = `unset CDPATH; cd -- "$1" && pwd && ls -1ALp`

// Folders lists the folders inside dir on another machine, and returns the full
// path of dir. A relative dir starts from the home folder of that machine.
func (c *Client) Folders(ctx context.Context, machine, dir string) (string, []string, error) {
	if dir == "" {
		dir = "."
	}
	var r struct {
		Stdout []byte `json:"stdout"`
	}
	err := c.Call(ctx, "machine.exec", map[string]any{
		"on": machine, "argv": []string{"sh", "-c", listScript, "sh", dir}, "timeout": 5,
	}, &r)
	if err != nil {
		return "", nil, err
	}
	// The exit code says nothing: a single dead link is enough for ls to fail.
	path, rest, ok := strings.Cut(string(r.Stdout), "\n")
	if !ok {
		return "", nil, errors.New("cannot read this folder")
	}
	var names []string
	for _, l := range strings.Split(rest, "\n") {
		if n, ok := strings.CutSuffix(l, "/"); ok {
			names = append(names, n)
		}
	}
	return path, names, nil
}

// Assign puts a session in a space of its machine, in a new tab. An empty space
// creates a new one.
func (c *Client) Assign(ctx context.Context, address, space string) error {
	if space == "" {
		space = newID("sp")
	}
	return c.Call(ctx, "terminal.label", map[string]any{
		"terminal": address,
		"labels":   map[string]string{"herdr.space": space, "herdr.tab": newID("tb")},
	}, nil)
}

func newID(prefix string) string {
	b := make([]byte, 16)
	rand.Read(b) // never returns an error
	return prefix + hex.EncodeToString(b)
}
