<h1 align="center">hc-deck</h1>

<p align="center">
  <b>The comfort of the Herdr app, in your terminal.</b><br>
  Every session on the left, the live one on the right, all of it running in herdr-core.
</p>

<p align="center">
  <a href="https://github.com/brvier/hc-deck/actions/workflows/ci.yml"><img src="https://github.com/brvier/hc-deck/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-a9b665" alt="MIT license"></a>
  <a href="README.fr.md">Lire en français</a>
</p>

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/img/gruvbox-light.png">
  <img src="docs/img/gruvbox-dark.png" alt="hc-deck: the list of sessions with their status on the left, a coding agent at work on the right">
</picture>

## Why

[Herdr](https://herdr.dev) keeps terminals and coding agents alive in the background. It comes as
several programs, and no single one of them ticked every box:

| | Sidebar with live status | Runs in a terminal | Same sessions as the phone |
|---|:---:|:---:|:---:|
| Herdr app (desktop) | ✓ | | ✓ |
| `herdr` (the original TUI) | ✓ | ✓ | |
| `hc` (the herdr-core CLI) | | ✓ | ✓ |
| **hc-deck** | ✓ | ✓ | ✓ |

The `herdr` TUI has its own server, so what you start there never shows up in the desktop app or on
your phone. Those two talk to [herdr-core](https://herdr.dev/core/). hc-deck does too: start an
agent at your desk, answer its question from the sofa, and pick it up again in a terminal.

## What it does

- **One list for everything**: the sessions of this machine and of every machine linked to it,
  grouped by space, with the status each program reports: `working`, `blocked`, `done`, `idle`.
- **Sessions without a space** are listed too. The desktop app hides them; here you can see them
  and move them into a space.
- **A real terminal on the right**: full-screen programs, colours, mouse, history, clipboard.
  Your keys go to the program untouched.
- **Looking is free**: watching a session changes nothing on your other screens. It takes the size
  of the pane only once you type in it.
- **Themes**: gruvbox light and dark, Catppuccin, Nord, Tokyo Night, or your terminal's colours.

## How it works

```mermaid
flowchart LR
    deck["<b>hc-deck</b><br>terminal"] --> core
    app["Herdr app<br>desktop"] --> core
    phone["Herdr app<br>phone"] -- SSH --> core
    core["<b>herdr-core</b><br>this machine"] --> s1["agents and shells"]
    core -- SSH --> remote["<b>herdr-core</b><br>other machines"] --> s2["agents and shells"]
```

hc-deck runs nothing itself. It is a window on herdr-core, reached through its local socket:
quit it, and every session keeps going.

## Install

You need Linux, [herdr-core](https://herdr.dev/core/) (`hc`, tested with 0.1.23) and Go 1.27 or later.
macOS is untested.

```sh
git clone https://github.com/brvier/hc-deck.git
cd hc-deck
make install    # builds, then copies to ~/.local/bin
hc-deck
```

`hc-deck --list` prints the list as plain text and exits.

## Keys

In the list:

| Key | Action |
|---|---|
| `↑` `↓`, `j` `k`, click | choose the session shown on the right |
| `Enter`, `→`, click on the right | type in the session |
| `n` | new session: machine, folder (`Tab` completes it, on other machines too), command |
| `a` | move a session without a space into one |
| `/` | filter |
| `t` | change theme |
| `q` | quit; nothing stops |

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/img/new-session-light.png">
  <img src="docs/img/new-session-dark.png" alt="hc-deck: the new session dialog, with the folders that match what is typed">
</picture>

In a session, every key goes to the program except:

| Key | Action |
|---|---|
| `Ctrl+Alt+←`, `Ctrl+\`, click on the left | back to the list |
| `Alt+↑` `Alt+↓` | previous or next session |
| `Shift+PageUp` `Shift+PageDown`, wheel | read the history |

To select text with the mouse, hold `Shift` while dragging.

## Themes

`t` opens a dialog and previews each theme on the whole screen, session included. The choice is
kept in `~/.config/hc-deck/config.toml`:

```toml
theme = "gruvbox"
```

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/img/theme-light.png">
  <img src="docs/img/theme-dark.png" alt="hc-deck: the theme dialog, with the chosen theme previewed on the whole screen">
</picture>

`gruvbox` (the default) picks light or dark from the background of your terminal. The others are
`gruvbox-dark`, `gruvbox-light`, `catppuccin-mocha`, `catppuccin-latte`, `nord`, `tokyo-night` and
`terminal`. Exact RGB colours chosen by a program are left alone.

## Good to know

- **Status** comes from the program itself, through OSC 7501. A plain shell has none, and hc-deck
  never guesses. `done` means finished, and not looked at yet.
- **Size**: a session has a single size, shared by all screens. Typing here resizes it on the phone
  too. When another screen takes over, hc-deck goes back to watching.
- **Spaces** belong to the desktop app: hc-deck reads them, and only adds a session that has none.
  Closing a space or a tab in the app ends the sessions in it.
- herdr-core's API is still a preview, so an update of `hc` may require one of hc-deck.

## See also

[hc-tui](https://github.com/followcat/hc-tui) and [rodeo](https://github.com/lukeed/rodeo) are two
other terminal interfaces for herdr-core, written in Rust and closer to the original Herdr TUI.
hc-deck is smaller on purpose: one list, one session.

## Development

```sh
make test    # vet and tests, with the race detector
make lint
HC_SESSION=playground hc server start    # a separate core to experiment with
HC_SESSION=playground ./hc-deck
```

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and
[CVT](https://github.com/charmbracelet/cvt).

## License

[MIT](LICENSE). A personal project, not affiliated with Herdr.
