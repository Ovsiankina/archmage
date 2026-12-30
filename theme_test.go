package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestLoadTheme(t *testing.T) {
	const kitty = "# a comment\n\nactive_border_color #ad1100\ncolor1   #ee4f64\nfont_family Fira Code\n"
	custom := builtin
	custom.accent = lipgloss.Color("#ad1100")
	custom.bad = lipgloss.Color("#ee4f64")
	custom.empty = lipgloss.Color("#123")
	custom.bar = "dots"
	accent := builtin
	accent.accent = lipgloss.Color("#ad1100")

	tests := []struct {
		name, config string // no file is written for ""
		want         theme
		complaints   []string // one per error, in no order
	}{
		{"no config", "", builtin, nil},
		{"all of it", "colors_from = 'COLORS'\n[colors]\naccent = 'active_border_color'\nbad = 'color1'\nempty = '#123'\n[bar]\nstyle = 'dots'\n", custom, nil},
		{"one bad color keeps the others", "colors_from = 'COLORS'\n[colors]\naccent = 'active_border_color'\ntitle = 'nope'\ndim = '#12'\ngood = 'font_family'\n", accent,
			[]string{`"nope"`, `"#12"`, `"font_family"`}},
		{"no such colors file", "colors_from = '/nowhere'\n[colors]\naccent = 'color1'\nbad = 'color1'\n", builtin, []string{"/nowhere"}},
		{"unknown role", "[colors]\nacent = '#ad1100'\n", builtin, []string{"acent"}},
		{"unknown setting", "[bars]\nstyle = 'dots'\n", builtin, []string{"bars"}},
		{"unknown style", "[bar]\nstyle = 'dot'\n", builtin, []string{`"dot"`}},
		{"not toml", "accent = \n", builtin, []string{"toml"}},
	}
	for _, tt := range tests {
		dir := t.TempDir()
		path, colors := filepath.Join(dir, "config.toml"), filepath.Join(dir, "colors.conf")
		os.WriteFile(colors, []byte(kitty), 0o644)
		if tt.config != "" {
			os.WriteFile(path, []byte(strings.ReplaceAll(tt.config, "COLORS", colors)), 0o644)
		}
		got, errs := loadTheme(path)
		if got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
		if len(errs) != len(tt.complaints) {
			t.Errorf("%s: complaints %v, want %d", tt.name, errs, len(tt.complaints))
			continue
		}
		var all strings.Builder
		for _, err := range errs {
			all.WriteString(err.Error() + "\n")
		}
		for _, c := range tt.complaints {
			if !strings.Contains(all.String(), c) {
				t.Errorf("%s: nothing says %s in %q", tt.name, c, all.String())
			}
		}
	}
}

func TestColorsFromHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	os.WriteFile(filepath.Join(home, "c.conf"), []byte("a #ad1100\n"), 0o644)
	path := filepath.Join(home, "config.toml")
	os.WriteFile(path, []byte("colors_from = '~/c.conf'\n[colors]\naccent = 'a'\n"), 0o644)
	if got, errs := loadTheme(path); got.accent != lipgloss.Color("#ad1100") || errs != nil {
		t.Errorf("got %v, %v", got.accent, errs)
	}
}
