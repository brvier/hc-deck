package hc

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Update is a new state, or the reason why there is none.
type Update struct {
	Snap Snapshot
	Err  error
}

const (
	debounce    = 200 * time.Millisecond
	docsMaxAge  = 15 * time.Second
	silenceMax  = 40 * time.Second // the core sends a heartbeat every 15 s
	backoffMin  = 500 * time.Millisecond
	backoffMost = 10 * time.Second
)

// Watch sends a state on every change and reconnects by itself, until ctx
// ends.
func (c *Client) Watch(ctx context.Context, out chan<- Update) {
	wait := backoffMin
	for ctx.Err() == nil {
		start := time.Now()
		err := c.follow(ctx, out)
		if ctx.Err() != nil || !send(ctx, out, Update{Err: err}) {
			return
		}
		if time.Since(start) > backoffMost {
			wait = backoffMin
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, backoffMost)
	}
}

func send(ctx context.Context, out chan<- Update, u Update) bool {
	select {
	case out <- u:
		return true
	case <-ctx.Done():
		return false
	}
}

func (c *Client) follow(ctx context.Context, out chan<- Update) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Subscribe before reading the state: no change slips in between.
	cn, err := c.dial(ctx)
	if err != nil {
		return err
	}
	defer cn.Close()
	defer context.AfterFunc(ctx, func() { cn.Close() })()
	cn.SetReadDeadline(time.Now().Add(callTimeout))
	if err := cn.request("events.subscribe", map[string]any{}); err != nil {
		return err
	}
	if err := cn.reply(nil); err != nil {
		return err
	}

	snap, err := c.Snapshot(ctx)
	if err != nil {
		return err
	}
	docsAt := time.Now()
	if !send(ctx, out, Update{Snap: snap}) {
		return ctx.Err()
	}

	// changed carries true when the spaces may have changed.
	changed := make(chan bool, 64)
	failed := make(chan error, 1)
	go func() {
		for {
			cn.SetReadDeadline(time.Now().Add(silenceMax))
			m, err := cn.next()
			if err != nil {
				failed <- err
				return
			}
			select {
			case changed <- touchesSpaces(m):
			case <-ctx.Done():
				return
			}
		}
	}()

	var due <-chan time.Time
	docs := false
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-failed:
			return errors.Join(errors.New("watching interrupted"), err)
		case d := <-changed:
			docs = docs || d
			if due == nil {
				due = time.After(debounce)
			}
		case <-due:
			due = nil
			if err := c.list(ctx, &snap); err != nil {
				return err
			}
			if docs || time.Since(docsAt) > docsMaxAge {
				snap.Docs = c.docs(ctx, snap.Machines, snap.Docs)
				docs, docsAt = false, time.Now()
			}
			if !send(ctx, out, Update{Snap: snap}) {
				return ctx.Err()
			}
		}
	}
}

func touchesSpaces(m message) bool {
	switch m.Method {
	case "heartbeat":
		return false
	case "event":
		var p struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(m.Params, &p) != nil {
			return true
		}
		switch p.Type {
		case "title", "status", "turn", "size", "foreground", "keep":
			return false
		}
	}
	return true
}
