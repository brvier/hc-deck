package theme

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func TestPalettes(t *testing.T) {
	hex := regexp.MustCompile(`^#[0-9a-f]{6}$`)
	for _, n := range Names {
		p := Get(n, "")
		if !known(n) || (p == nil) != (n == Terminal) {
			t.Errorf("%s : %v", n, p)
		}
		if p == nil {
			continue
		}
		for _, c := range append([]string{p.Side, p.Soft, p.Select, p.Accent}, func() []string { a := p.Ansi(); return a[:] }()...) {
			if !hex.MatchString(c) {
				t.Errorf("%s: colour %q", n, c)
			}
		}
	}
	if Get("gruvbox", "#fbf1c7") != palettes["gruvbox-light"] || Get("gruvbox", "#282828") != palettes["gruvbox-dark"] {
		t.Error("gruvbox does not follow the background of the terminal")
	}
}

func TestConfig(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	if n, err := Load(); n != Default || err != nil {
		t.Error(n, err)
	}
	if err := Save("nord"); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(d, "hc-deck", "config.toml")
	os.WriteFile(f, []byte("# mine\ntheme = 'nord' # here\nother = 1\n"), 0o644)
	if err := Save("gruvbox-light"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); string(b) != "# mine\ntheme = \"gruvbox-light\"\nother = 1\n" {
		t.Errorf("%s", b)
	}
	if n, err := Load(); n != "gruvbox-light" || err != nil {
		t.Error(n, err)
	}
	os.WriteFile(f, []byte("theme = \"x\""), 0o644)
	if n, err := Load(); n != Default || err == nil {
		t.Error(n, err)
	}
}

func TestConfigPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, d := range []string{"", "relative"} {
		t.Setenv("XDG_CONFIG_HOME", d)
		if p, err := path(); p != filepath.Join(home, ".config", "hc-deck", "config.toml") || err != nil {
			t.Errorf("XDG_CONFIG_HOME=%q: %s %v", d, p, err)
		}
	}
}

// The black themes are made to be read: every text reaches the 4.5 of WCAG AA on its background.
func TestBlackIsReadable(t *testing.T) {
	light := func(hex string) (l float64) {
		for i, k := range []float64{0.2126, 0.7152, 0.0722} {
			n, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
			v := float64(n) / 255
			if v <= 0.04045 {
				v /= 12.92
			} else {
				v = math.Pow((v+0.055)/1.055, 2.4)
			}
			l += k * v
		}
		return l
	}
	for _, name := range []string{"black", "black-cyan"} {
		p := palettes[name]
		check := func(fg, bg string) {
			a, b := light(fg), light(bg)
			if c := (max(a, b) + 0.05) / (min(a, b) + 0.05); c < 4.5 {
				t.Errorf("%s: %s on %s: contrast %.1f", name, fg, bg, c)
			}
		}
		for _, c := range append([]string{p.Fg, p.Soft, p.Bright, p.Muted, p.Accent}, append(p.Normal[:], p.Vivid[:]...)...) {
			check(c, p.Bg)
			check(c, p.Side)
		}
		check(p.Bright, p.Select)
	}
}
