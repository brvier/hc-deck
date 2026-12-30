# hc-deck

Go TUI (Bubble Tea v1) on top of herdr-core. Interface, comments and docs in English (`README.fr.md` is the French README).

- `internal/hc`: JSON-RPC client over a Unix socket, one connection per call; `watch.go` follows events, `stream.go` opens the stream of a session (framed mode).
- `internal/model`: pure function, from state to machines, spaces and "No space". `Clean` on any outside text.
- `internal/term`: `screen.go` is the emulated screen (cvt), `repeat.go` works around a cvt bug (REP after a non-ASCII character, seen in 1.0.1), `router.go` shares the keyboard between the list and the session (raw bytes).
- `internal/theme`: palettes (Omarchy colour names) and configuration.
- `internal/ui`: Bubble Tea; `live.go` handles the session on screen, `style.go` the colours (every style carries its background).

Rules: never write the `herdr-app` document (it belongs to the desktop app), assign only through the
`herdr.space` and `herdr.tab` labels. Watching = `observe` (no effect elsewhere), typing = active
attach (imposes the size). A session that stops always gives the keyboard back. Do not pass `caller`
to `terminal.run`: the session would die with the one hc-deck runs in.

Tests: `make test`. Try things on a separate core: `HC_SESSION=playground hc server start`.
