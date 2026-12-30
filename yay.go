package main

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// yayOptions is what yay takes: all of pacman's, and its own.
var yayOptions = func() options {
	o := options{
		operations: pacmanOptions.operations + "BGPWY",
		short:      pacmanOptions.short + "BGPWYaN",
		long:       maps.Clone(pacmanOptions.long),
		valued: append(slices.Clone(pacmanOptions.valued),
			"answerclean", "answerdiff", "answeredit", "answerupgrade", "aurrpcurl", "aururl",
			"builddir", "completioninterval", "editor", "editorflags", "git", "gitflags", "gpg",
			"gpgflags", "makepkg", "makepkgconf", "mflags", "pacman", "requestsplitn", "searchby",
			"sortby", "sudo", "sudoflags"),
	}
	maps.Copy(o.long, map[string]string{
		"build": "B", "getpkgbuild": "G", "show": "P", "web": "W", "yay": "Y",
		"aur": "a", "repo": "N",
		"complete": "c", "currentconfig": "g", "defaultconfig": "d", "news": "w",
		"numberupgrades": "u", "stats": "s",
	})
	for _, flag := range []string{
		"afterclean", "askremovemake", "askyesremovemake", "batchinstall", "bottomup", "cleanafter",
		"cleanmenu", "combinedupgrade", "devel", "diffmenu", "doublelineresults", "editmenu", "force",
		"gendb", "keepsrc", "noanswerclean", "noanswerdiff", "noansweredit", "noanswerupgrade",
		"nomakepkgconf", "norebuild", "noredownload", "noremovemake", "pgpfetch", "provides", "rebuild",
		"rebuildall", "rebuildtree", "redownload", "redownloadall", "removemake", "save",
		"separatesources", "singlelineresults", "sudoloop", "topdown", "useask",
	} {
		o.long[flag] = flag
	}
	return o
}()

var (
	// "aur/name version (+votes popularity) " or "extra/name version (download
	// size installed size) ", then marks. In its menu yay puts a number first.
	yayHitRE = regexp.MustCompile(`^(?:(\d+) )?(\S+)/(\S+) (\S+) \((\+\d+ [\d.]+|[\d.]+ \S+ [\d.]+ \S+)\) ?(.*)$`)
	// The marks: "[age]" or "[group group]", then what is to be known of it.
	yayMarkRE = regexp.MustCompile(`^(?:\[([^\]]*)\]|\((Orphaned)\)|\((Out-of-date): ([^)]*)\)|\((Installed(?:: [^)]*)?)\)) ?`)
)

// yayHit is one search result of yay.
type yayHit struct{ number, repo, name, note, about, installed, version string }

func parseYayHit(line string) (yayHit, bool) {
	m := yayHitRE.FindStringSubmatch(line)
	if m == nil {
		return yayHit{}, false
	}
	h := yayHit{number: m[1], repo: m[2], name: m[3], version: m[4], about: m[5]}
	var notes []string
	for rest := m[6]; rest != ""; {
		mark := yayMarkRE.FindStringSubmatch(rest)
		switch {
		case mark == nil:
			return yayHit{}, false
		case mark[1] != "":
			h.about += " " + mark[1]
		case mark[2] != "":
			notes = append(notes, "orphaned")
		case mark[3] != "":
			notes = append(notes, "out-of-date "+mark[4])
		case mark[5] != "":
			h.installed = installed(mark[5])
		}
		rest = rest[len(mark[0]):]
	}
	if len(notes) > 0 {
		h.note = warnStyle.Render(strings.Join(notes, ", "))
	}
	return h, true
}

// yay -Ss: its results, each with an indented description under it
func paintYaySearch(out string) (string, bool) {
	var rows [][]string
	for _, l := range lines(out) {
		if h, ok := parseYayHit(l); ok {
			rows = append(rows, []string{h.repo, h.name, h.note, h.about, h.installed, h.version, ""})
		} else if text := strings.TrimLeft(l, " "); text != l && len(rows) > 0 {
			rows[len(rows)-1][6] = text
		} else {
			return "", false
		}
	}
	if len(rows) == 0 {
		return "", false
	}
	return grid(2, []string{"Repo", "Package", "Note", "About", "Installed", "Version"}, rows) + count(len(rows), "package"), true
}

// yay -Ps: "==> what: value" and "package: size", in parts between lines of "="
func paintStats(out string) (string, bool) {
	var painted []string
	parts := 0
	for _, l := range lines(out) {
		if strings.Trim(l, "=") == "" {
			parts++
			continue
		}
		text, arrow := strings.CutPrefix(l, "==> ")
		// The last colon: a path can have one too.
		i := strings.LastIndex(text, ": ")
		switch {
		case arrow && i < 0: // a heading
			if parts > 1 {
				painted = append(painted, "")
			}
			painted = append(painted, leader("  "+titleStyle.Render(strings.TrimSuffix(text, ":")), ""))
		case i >= 0 && len(painted) > 0:
			painted = append(painted, leader("  "+text[:i], text[i+2:]))
		default:
			return "", false
		}
	}
	return strings.Join(painted, "\n"), len(painted) > 0
}

// menu paints the numbered results yay lets the user choose from. They can not
// wait for the last one like a list does: yay asks its question right after.
type menu struct {
	hit bool // the last line was a result, so its description is next
}

// paint takes whole lines, and leaves those that are not of a menu alone.
func (m *menu) paint(b []byte) []byte {
	var out strings.Builder
	for l := range strings.SplitAfterSeq(string(b), "\n") {
		line := strings.TrimRight(l, "\r\n")
		end := l[len(line):] // a read can end between the \r and the \n
		text := ansi.Strip(line)
		h, ok := parseYayHit(text)
		switch {
		case ok && h.number != "":
			var values []string
			for _, s := range []string{
				h.note, dimStyle.Render(h.about), okStyle.Render(h.installed), dimStyle.Render(h.version),
			} {
				if lipgloss.Width(s) > 0 {
					values = append(values, s)
				}
			}
			start := fmt.Sprintf("  %s  %s  %s", titleStyle.Render(fmt.Sprintf("%3s", h.number)), dimStyle.Render(fmt.Sprintf("%-8s", h.repo)), h.name)
			l = raw(leader(start, strings.Join(values, "  "))) + end
		case m.hit && strings.HasPrefix(text, "    "):
			l = raw(dimStyle.Render(under(7, strings.TrimSpace(text)))) + end
			ok = false
		default:
			ok = false
		}
		if text != "" {
			m.hit = ok
		}
		out.WriteString(l)
	}
	return []byte(out.String())
}

// raw is s for a terminal in raw mode, which does not go back to the first
// column by itself.
func raw(s string) string {
	return strings.ReplaceAll(lipgloss.Sprint(s), "\n", "\r\n")
}
