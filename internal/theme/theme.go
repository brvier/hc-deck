// Package theme holds the palettes and the user's choice.
package theme

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/BurntSushi/toml"
)

// Palette follows the colour names of Omarchy themes (#rrggbb).
type Palette struct {
	Bg, Side, Fg, Soft, Bright string // background, list background, texts
	Muted, Select, Accent      string
	// Red, green, yellow, blue, magenta, cyan.
	Normal, Vivid [6]string
}

// Ansi returns the sixteen base colours, laid out as Omarchy does.
func (p *Palette) Ansi() [16]string {
	n, v := p.Normal, p.Vivid
	return [16]string{
		p.Bg, n[0], n[1], n[2], n[3], n[4], n[5], p.Fg,
		p.Muted, v[0], v[1], v[2], v[3], v[4], v[5], p.Bright,
	}
}

const (
	Default  = "gruvbox"
	Terminal = "terminal"
)

// Names is the order of the menu.
var Names = []string{
	"gruvbox", "gruvbox-dark", "gruvbox-light",
	"catppuccin-mocha", "catppuccin-latte", "nord", "tokyo-night", "black", "black-cyan", Terminal,
}

// About explains the names that do not speak for themselves.
var About = map[string]string{
	"gruvbox":    "light or dark, like the terminal",
	"black":      "plain black, high contrast",
	"black-cyan": "black everywhere, cyan and violet",
	Terminal:     "the colours of the terminal",
}

var palettes = map[string]*Palette{
	"gruvbox-dark": {
		Bg: "#282828", Side: "#1e1e1e", Fg: "#d4be98", Soft: "#bdae93", Bright: "#d4be98",
		Muted: "#665c54", Select: "#504945", Accent: "#7daea3",
		Normal: [6]string{"#ea6962", "#a9b665", "#d8a657", "#7daea3", "#d3869b", "#89b482"},
		Vivid:  [6]string{"#ea6962", "#a9b665", "#d8a657", "#7daea3", "#d3869b", "#89b482"},
	},
	"gruvbox-light": {
		Bg: "#fbf1c7", Side: "#f2e5bc", Fg: "#654735", Soft: "#7c6f64", Bright: "#4f3829",
		Muted: "#a89984", Select: "#d5c4a1", Accent: "#45707a",
		Normal: [6]string{"#c14a4a", "#6c782e", "#b47109", "#45707a", "#945e80", "#4c7a5d"},
		Vivid:  [6]string{"#c14a4a", "#6c782e", "#b47109", "#45707a", "#945e80", "#4c7a5d"},
	},
	"catppuccin-mocha": {
		Bg: "#1e1e2e", Side: "#161622", Fg: "#cdd6f4", Soft: "#bac2de", Bright: "#cdd6f4",
		Muted: "#585b70", Select: "#45475a", Accent: "#89b4fa",
		Normal: [6]string{"#f38ba8", "#a6e3a1", "#f9e2af", "#89b4fa", "#f5c2e7", "#94e2d5"},
		Vivid:  [6]string{"#f38ba8", "#a6e3a1", "#f9e2af", "#89b4fa", "#f5c2e7", "#94e2d5"},
	},
	"catppuccin-latte": {
		Bg: "#eff1f5", Side: "#e3e4e8", Fg: "#4c4f69", Soft: "#5c5f77", Bright: "#4c4f69",
		Muted: "#acb0be", Select: "#ccd0da", Accent: "#1e66f5",
		Normal: [6]string{"#d20f39", "#40a02b", "#df8e1d", "#1e66f5", "#ea76cb", "#179299"},
		Vivid:  [6]string{"#d20f39", "#40a02b", "#df8e1d", "#1e66f5", "#ea76cb", "#179299"},
	},
	"nord": {
		Bg: "#2e3440", Side: "#222730", Fg: "#d8dee9", Soft: "#adb5c4", Bright: "#d8dee9",
		Muted: "#4c566a", Select: "#434c5e", Accent: "#81a1c1",
		Normal: [6]string{"#bf616a", "#a3be8c", "#ebcb8b", "#81a1c1", "#b48ead", "#88c0d0"},
		Vivid:  [6]string{"#bf616a", "#a3be8c", "#ebcb8b", "#81a1c1", "#b48ead", "#8fbcbb"},
	},
	// A plain black terminal: grey text, white titles, bright colours.
	"black": {
		Bg: "#000000", Side: "#0e0e0e", Fg: "#c7c7c7", Soft: "#a0a0a0", Bright: "#ffffff",
		Muted: "#7f7f7f", Select: "#333333", Accent: "#7c9cff",
		Normal: [6]string{"#f0524a", "#00c300", "#c7c400", "#5c7cff", "#d65fd3", "#00c5c7"},
		Vivid:  [6]string{"#ff6e67", "#5ffa67", "#fffc67", "#8c9eff", "#ff77ff", "#60fdff"},
	},
	// The same black for the list and the session, with the bright colours only.
	"black-cyan": {
		Bg: "#000000", Side: "#000000", Fg: "#c7c7c7", Soft: "#a0a0a0", Bright: "#ffffff",
		Muted: "#7f7f7f", Select: "#333333", Accent: "#60fdff",
		Normal: [6]string{"#ff6d67", "#5ffa67", "#fffc67", "#787ff3", "#ff77ff", "#60fdff"},
		Vivid:  [6]string{"#ff6d67", "#5ffa67", "#fffc67", "#787ff3", "#ff77ff", "#60fdff"},
	},
	"tokyo-night": {
		Bg: "#1a1b26", Side: "#13141c", Fg: "#a9b1d6", Soft: "#b4bee6", Bright: "#c0caf5",
		Muted: "#414868", Select: "#292e42", Accent: "#7aa2f7",
		Normal: [6]string{"#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#ad8ee6", "#449dab"},
		Vivid:  [6]string{"#ff7a93", "#b9f27c", "#ff9e64", "#7da6ff", "#bb9af7", "#0db9d7"},
	},
}

// Get returns a palette, or nil to keep the terminal's colours.
// terminalBg is the terminal's background, empty when unknown.
func Get(name, terminalBg string) *Palette {
	if name == "gruvbox" {
		name = "gruvbox-dark"
		if isLight(terminalBg) {
			name = "gruvbox-light"
		}
	}
	return palettes[name]
}

func isLight(hex string) bool {
	if len(hex) != 7 {
		return false
	}
	n, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return false
	}
	r, g, b := n>>16, n>>8&255, n&255
	return 299*r+587*g+114*b > 128*1000
}

func known(name string) bool { return name == "gruvbox" || name == Terminal || palettes[name] != nil }

// path is the same on every system, next to the settings of hc: os.UserConfigDir
// would answer ~/Library/Application Support on macOS and ignore XDG_CONFIG_HOME.
func path() (string, error) {
	d := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(d) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		d = filepath.Join(home, ".config")
	}
	return filepath.Join(d, "hc-deck", "config.toml"), nil
}

// Load reads the chosen theme. On error it also returns the default one.
func Load() (string, error) {
	p, err := path()
	if err != nil {
		return Default, err
	}
	var c struct {
		Theme string `toml:"theme"`
	}
	if _, err := toml.DecodeFile(p, &c); errors.Is(err, fs.ErrNotExist) {
		return Default, nil
	} else if err != nil {
		return Default, fmt.Errorf("%s : %w", p, err)
	}
	if c.Theme == "" {
		return Default, nil
	}
	if !known(c.Theme) {
		return Default, fmt.Errorf("unknown theme: %s", c.Theme)
	}
	return c.Theme, nil
}

var themeLine = regexp.MustCompile(`(?m)^[ \t]*theme[ \t]*=.*$`)

// Save records the theme and leaves the rest of the file alone.
func Save(name string) error {
	p, err := path()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	line := "theme = " + strconv.Quote(name)
	if themeLine.Match(b) {
		b = themeLine.ReplaceAllLiteral(b, []byte(line))
	} else {
		b = append([]byte(line+"\n"), b...)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}
