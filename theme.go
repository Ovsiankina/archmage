package main

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"charm.land/bubbles/v2/progress"
	"charm.land/lipgloss/v2"
	"github.com/BurntSushi/toml"
)

// theme is what the user can change, in ~/.config/archmage/config.toml.
// Everything in it is optional:
//
//	# Lines of "name value", such as a kitty theme. Its names can be used below.
//	colors_from = "~/.config/kitty/current-theme.conf"
//
//	[colors]           # a name from that file, or "#rrggbb"
//	accent = "color4"  # borders, directories, the bar
//	title  = "#EE6FF8" # headers, "::", the far end of a gradient bar
//	dim    = "#808080" # versions, counts, notes
//	good   = "#04B575"
//	warn   = "#FFD75F"
//	bad    = "#FF5F87"
//	empty  = "#606060" # the part of a bar still to go
//	leader = "#606060" # the dots between a name and its value
//
//	[bar]
//	style = "dots"     # or "gradient"
type theme struct {
	accent, title, dim, good, warn, bad, empty, leader color.Color

	bar string // a key of barStyles
}

var builtin = theme{
	accent: lipgloss.Color("#5A56E0"),
	title:  lipgloss.Color("#EE6FF8"),
	dim:    lipgloss.Color("#808080"),
	good:   lipgloss.Color("#04B575"),
	warn:   lipgloss.Color("#FFD75F"),
	bad:    lipgloss.Color("#FF5F87"),
	empty:  lipgloss.Color("#606060"),
	leader: lipgloss.Color("#606060"),
	bar:    "gradient",
}

// barStyles draw a bar width cells wide, filled up to v, from 0 to 1.
var barStyles = map[string]func(width int, v float64) string{
	"gradient": gradient,
	"dots":     dots,
}

func gradient(width int, v float64) string {
	bar := progress.New(progress.WithColors(current.accent, current.title), progress.WithoutPercentage(), progress.WithWidth(width))
	bar.EmptyColor = current.empty
	return bar.ViewAs(v)
}

var (
	current theme

	titleStyle, dirStyle, dimStyle, okStyle, warnStyle, badStyle, leaderStyle lipgloss.Style

	columnStyle map[string]lipgloss.Style // how the cells under a given header are printed
	prefixStyle map[string]lipgloss.Style // how pacman's own prefixes are, see tint
)

func init() { setTheme(builtin) }

func setTheme(t theme) {
	current = t
	fg := lipgloss.NewStyle().Foreground

	titleStyle = fg(t.title).Bold(true)
	dirStyle = fg(t.accent)
	dimStyle = fg(t.dim)
	okStyle = fg(t.good)
	warnStyle = fg(t.warn).Bold(true)
	badStyle = fg(t.bad)
	leaderStyle = fg(t.leader)

	columnStyle = map[string]lipgloss.Style{
		"Version":    dimStyle,
		"Repo":       dimStyle,
		"Groups":     dimStyle,
		"About":      dimStyle,
		"Installed":  okStyle,
		"Available":  okStyle,
		"Painted as": dimStyle,
	}
	prefixStyle = map[string]lipgloss.Style{
		"::":       titleStyle,
		"==>":      titleStyle,
		" ->":      warnStyle,
		"error:":   badStyle.Bold(true),
		"warning:": warnStyle,
	}
}

// useConfig applies the user's theme. A mistake in it is worth a warning,
// never a reason not to run pacman.
func useConfig() {
	dir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	path := filepath.Join(dir, "archmage", "config.toml")
	t, errs := loadTheme(path)
	setTheme(t)
	for _, err := range errs {
		lipgloss.Fprintln(os.Stderr, warnStyle.Render("archmage:"), path+":", err)
	}
}

var hexRE = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}){1,2}$`)

// loadTheme reads the config at path over the built-in theme. What it can not
// use stays built in and is one of the errors; no file at all is not an error.
func loadTheme(path string) (theme, []error) {
	t := builtin
	var file struct {
		ColorsFrom string            `toml:"colors_from"`
		Colors     map[string]string `toml:"colors"`
		Bar        struct {
			Style string `toml:"style"`
		} `toml:"bar"`
	}
	meta, err := toml.DecodeFile(path, &file)
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil
	} else if err != nil {
		return t, []error{err}
	}

	var errs []error
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		errs = append(errs, fmt.Errorf("unknown setting %s", unknown[0]))
	}

	names, namesErr := readColors(file.ColorsFrom)
	if namesErr != nil {
		errs = append(errs, namesErr)
	}
	roles := map[string]*color.Color{
		"accent": &t.accent, "title": &t.title, "dim": &t.dim,
		"good": &t.good, "warn": &t.warn, "bad": &t.bad, "empty": &t.empty,
		"leader": &t.leader,
	}
	for role, value := range file.Colors {
		to, known := roles[role]
		if !known {
			errs = append(errs, fmt.Errorf("unknown color %s", role))
			continue
		}
		hex := value
		if !strings.HasPrefix(value, "#") {
			if namesErr != nil {
				continue // said once already
			}
			hex = names[value]
		}
		if !hexRE.MatchString(hex) {
			errs = append(errs, fmt.Errorf("%s = %q is neither a #hex color nor the name of one in colors_from", role, value))
			continue
		}
		*to = lipgloss.Color(hex)
	}

	if style := file.Bar.Style; barStyles[style] != nil {
		t.bar = style
	} else if style != "" {
		errs = append(errs, fmt.Errorf("unknown bar style %q", style))
	}
	return t, errs
}

// readColors reads lines of "name value", the way kitty writes them.
func readColors(path string) (map[string]string, error) {
	if path == "" {
		return nil, nil
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, rest)
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, l := range lines(string(text)) {
		if f := strings.Fields(l); len(f) == 2 {
			names[f[0]] = f[1]
		}
	}
	return names, nil
}
