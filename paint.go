package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/list"
	"charm.land/lipgloss/v2/table"
	"charm.land/lipgloss/v2/tree"
	"golang.org/x/term"
)

// A painter turns what pacman printed into charm components. It reports false
// when the text is not the shape it expects, and pacman's output is then
// printed exactly as it was written.
type painter func(out string) (string, bool)

// lines splits out into lines, without the newline that ends the last one.
func lines(out string) []string {
	out = strings.TrimRight(out, "\n")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// match applies re to every line of out and returns the groups it captured,
// or false as soon as one line does not match.
func match(out string, re *regexp.Regexp) ([][]string, bool) {
	var rows [][]string
	for _, l := range lines(out) {
		m := re.FindStringSubmatch(l)
		if m == nil {
			return nil, false
		}
		rows = append(rows, m[1:])
	}
	return rows, len(rows) > 0
}

func termWidth() int {
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
		return w
	}
	return 80
}

// lineWidth is how wide lines with dots in them are. On a very wide terminal
// they stop early: the eye loses the line on a longer way.
func lineWidth() int { return min(termWidth(), 150) - 2 }

// leader puts left and right at the two ends of a line, with dots between
// them. Without a right the dots run to the end, and where there is no room for
// both, right goes on a line of its own.
func leader(left, right string) string {
	gap := lineWidth() - lipgloss.Width(left) - lipgloss.Width(right)
	switch {
	case right == "":
		return left + " " + leaderStyle.Render(strings.Repeat(".", max(gap-1, 0)))
	case gap < 1:
		return left + "\n" + atEnd(right)
	}
	return left + " " + leaderStyle.Render(strings.Repeat(".", max(gap-2, 0))) + strings.Repeat(" ", min(gap-1, 1)) + right
}

// atEnd puts s at the right end of a line.
func atEnd(s string) string {
	return strings.Repeat(" ", max(lineWidth()-lipgloss.Width(s), 0)) + s
}

// under is text that belongs to the line above it.
func under(by int, s string) string {
	indent := strings.Repeat(" ", by)
	return indent + strings.ReplaceAll(wrap(s, max(lineWidth()-len(indent), minWrap)), "\n", "\n"+indent)
}

// grid draws rows as lines with dots in them: the first left columns at the
// start, the others at the end. Columns that are empty in every row are
// dropped, and a line that does not fit in them closes up. A row can have one cell more than there are headers, the text that
// goes under it.
func grid(left int, headers []string, rows [][]string) string {
	widths := make([]int, len(headers))
	for c := range headers {
		for _, r := range rows {
			widths[c] = max(widths[c], lipgloss.Width(r[c]))
		}
		if widths[c] > 0 {
			widths[c] = max(widths[c], lipgloss.Width(headers[c]))
		}
	}

	line := func(cells []string, style func(c int) lipgloss.Style) string {
		var start, end string
		var closed []string // end, without the padding
		for c, width := range widths {
			if width == 0 {
				continue
			}
			pad := strings.Repeat(" ", width-lipgloss.Width(cells[c]))
			cell := style(c).Render(cells[c])
			if c >= left && cells[c] != "" {
				closed = append(closed, cell)
			}
			switch {
			case c < left-1:
				start += "  " + cell + pad
			case c < left:
				start += "  " + cell
			case end != "":
				end += "  " + pad + cell
			case cells[c] != "": // up to the first one that is there it is all dots
				end = cell
			}
		}
		if end == "" && len(headers) > left {
			return start
		}
		if lipgloss.Width(start)+lipgloss.Width(end) >= lineWidth() {
			end = strings.Join(closed, "  ")
		}
		return leader(start, end)
	}

	out := []string{line(headers, func(int) lipgloss.Style { return titleStyle })}
	for _, r := range rows {
		if len(headers) == left {
			out = append(out, "  "+strings.Join(r, "  "))
		} else {
			out = append(out, line(r, func(c int) lipgloss.Style { return columnStyle[headers[c]] }))
		}
		if len(r) > len(headers) && r[len(headers)] != "" {
			out = append(out, dimStyle.Render(under(4, r[len(headers)])))
		}
	}
	return strings.Join(out, "\n")
}

// columns draws rows side by side, for text that is to be read and not looked up.
func columns(headers []string, rows [][]string) string {
	t := table.New().Border(lipgloss.Border{}).
		BorderTop(false).BorderBottom(false).BorderLeft(false).BorderRight(false).
		BorderHeader(false).BorderColumn(false)
	return fit(t, headers, rows).StyleFunc(func(row, col int) lipgloss.Style {
		s := lipgloss.NewStyle().PaddingLeft(2)
		if row == table.HeaderRow {
			return s.Inherit(titleStyle)
		}
		return s.Inherit(columnStyle[headers[col]])
	}).Headers(headers...).String()
}

// minWrap is the narrowest the last column of a table is wrapped to.
const minWrap = 20

// fit adds rows to t, keeping it no wider than the terminal. The last column
// holds the free text (a description, a list of files), so it is the one that
// is wrapped to make room; if that is not enough, every column gives some.
func fit(t *table.Table, headers []string, rows [][]string) *table.Table {
	last := len(rows[0]) - 1
	widths := make([]int, last+1)
	for _, r := range append(rows, headers) {
		for c, cell := range r {
			widths[c] = max(widths[c], lipgloss.Width(cell))
		}
	}
	natural := 0
	for _, w := range widths {
		natural += w + 2 // the padding
	}

	if over := natural - termWidth(); over > 0 {
		if room := widths[last] - over; room >= minWrap {
			for _, r := range rows {
				r[last] = wrap(r[last], room)
			}
		} else {
			t.Width(termWidth())
		}
	}
	return t.Rows(rows...)
}

// wrap breaks s at spaces so that no line is wider than width. lipgloss.Wrap
// also breaks at hyphens, which here are in the middle of package names, so
// it only gets the words that are too long to fit on a line of their own.
func wrap(s string, width int) string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		cur := ""
		for _, word := range strings.Split(line, " ") {
			if cur != "" && lipgloss.Width(cur+" "+word) <= width {
				cur += " " + word
				continue
			}
			if cur != "" {
				out = append(out, strings.TrimRight(cur, " "))
			}
			pieces := strings.Split(lipgloss.Wrap(word, width, ""), "\n")
			out = append(out, pieces[:len(pieces)-1]...)
			cur = pieces[len(pieces)-1]
		}
		out = append(out, strings.TrimRight(cur, " "))
	}
	return strings.Join(out, "\n")
}

// count is the line under a list: "3 packages".
func count(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return "\n\n" + dimStyle.Render(atEnd(fmt.Sprintf("%d %s", n, noun)))
}

// installed turns what pacman puts in "[installed]" or "[installed: 1.0-1]"
// into a tick, followed by the installed version when it is not the listed one.
func installed(note string) string {
	if note == "" {
		return ""
	}
	if _, version, differs := strings.Cut(note, ": "); differs {
		return "✓ " + version
	}
	return "✓"
}

// -Q, -Qe, -Qm, ...: "name version"
var packageRE = regexp.MustCompile(`^(\S+) (\S+)$`)

func paintPackages(out string) (string, bool) {
	rows, ok := match(out, packageRE)
	if !ok {
		return "", false
	}
	return grid(1, []string{"Package", "Version"}, rows) + count(len(rows), "package"), true
}

// -Qu: "name 1.0-1 -> 1.1-1", then "[ignored]" for a held back package
var upgradeRE = regexp.MustCompile(`^(\S+) (\S+) -> (\S+)(?: (\[.*\]))?$`)

func paintUpgrades(out string) (string, bool) {
	rows, ok := match(out, upgradeRE)
	if !ok {
		return "", false
	}
	for i, r := range rows {
		rows[i] = []string{r[0], r[3], r[1], r[2]}
	}
	return grid(1, []string{"Package", "Note", "Version", "Available"}, rows) + count(len(rows), "upgrade"), true
}

// -Sl: "repo name version", then "[installed]" or "[installed: version]"
var repoRE = regexp.MustCompile(`^(\S+) (\S+) (\S+)(?: \[(.*)\])?$`)

func paintRepo(out string) (string, bool) {
	rows, ok := match(out, repoRE)
	if !ok {
		return "", false
	}
	for i, r := range rows {
		rows[i] = []string{r[0], r[1], installed(r[3]), r[2]}
	}
	return grid(2, []string{"Repo", "Package", "Installed", "Version"}, rows) + count(len(rows), "package"), true
}

// -Ss, -Qs, -F: "repo/name version (groups) [installed]", then indented lines
// that belong to it: its description, or the files that matched.
var hitRE = regexp.MustCompile(`^(\S+)/(\S+) (\S+)(?: \((.*?)\))?(?: \[(.*)\])?$`)

func paintSearch(out string) (string, bool) {
	if s, ok := paintYaySearch(out); ok {
		return s, true
	}
	var rows [][]string
	for _, l := range lines(out) {
		if indented := strings.TrimLeft(l, " "); indented != l {
			if len(rows) == 0 {
				return "", false
			}
			last := rows[len(rows)-1]
			last[5] = strings.TrimPrefix(last[5]+"\n"+indented, "\n")
			continue
		}
		m := hitRE.FindStringSubmatch(l)
		if m == nil {
			return "", false
		}
		rows = append(rows, []string{m[1], m[2], m[4], installed(m[5]), m[3], ""})
	}
	if len(rows) == 0 {
		return "", false
	}
	return grid(2, []string{"Repo", "Package", "Groups", "Installed", "Version"}, rows) + count(len(rows), "package"), true
}

// -F <path> answers like -Qo; -F <name> and -Fx answer like a search.
func paintFileSearch(out string) (string, bool) {
	if s, ok := paintOwner(out); ok {
		return s, true
	}
	return paintSearch(out)
}

// -Qo: "/usr/bin/ls is owned by coreutils 9.5-1" (pacman translates this one)
var ownerRE = regexp.MustCompile(`^(.+) is owned by (\S+) (\S+)$`)

func paintOwner(out string) (string, bool) {
	rows, ok := match(out, ownerRE)
	if !ok {
		return "", false
	}
	return grid(1, []string{"File", "Package", "Version"}, rows), true
}

// -Qg, -Sg <group>, -Sgg: "group member"; -Sg alone: "group"
var groupRE = regexp.MustCompile(`^(\S+)(?: (\S+))?$`)

func paintGroups(out string) (string, bool) {
	rows, ok := match(out, groupRE)
	if !ok {
		return "", false
	}
	noun := "group"
	if rows[0][1] != "" {
		noun = "package"
	}
	return grid(1, []string{"Group", "Package"}, rows) + count(len(rows), noun), true
}

// -Qk: "bash: 269 total files, 0 missing files"; -Qkk counts altered files
var checkRE = regexp.MustCompile(`^(\S+): (\d+) [^,]+, (\d+) (\S+)`)

func paintCheck(out string) (string, bool) {
	rows, ok := match(out, checkRE)
	if !ok {
		return "", false
	}
	what := strings.ToUpper(rows[0][3][:1]) + rows[0][3][1:] // "Missing" or "Altered"
	for i, r := range rows {
		if r[2] == "0" {
			r[2] = okStyle.Render(r[2])
		} else {
			r[2] = badStyle.Render(r[2])
		}
		rows[i] = r[:3]
	}
	return grid(1, []string{"Package", "Files", what}, rows), true
}

// -Sp, -Rp, -Up: one target per line, in whatever --print-format asked for
func paintTargets(out string) (string, bool) {
	var rows [][]string
	for _, l := range lines(out) {
		rows = append(rows, []string{l})
	}
	if len(rows) == 0 {
		return "", false
	}
	return grid(1, []string{"Target"}, rows) + count(len(rows), "target"), true
}

// -T: the dependencies that are not satisfied, one per line
func paintMissing(out string) (string, bool) {
	deps := lines(out)
	if len(deps) == 0 {
		return "", false
	}
	l := list.New().
		Enumerator(func(list.Items, int) string { return "✗" }).
		EnumeratorStyle(badStyle.Padding(0, 1))
	for _, d := range deps {
		l.Item(d)
	}
	return l.String(), true
}

// -Dk: pacman only writes to stdout when it found nothing wrong
func paintOK(out string) (string, bool) {
	ls := lines(out)
	for i, l := range ls {
		ls[i] = okStyle.Render(" ✓ ") + l
	}
	return strings.Join(ls, "\n"), len(ls) > 0
}

// -Qc: free text
func paintText(out string) (string, bool) {
	out = strings.Trim(out, "\n")
	return "  " + strings.ReplaceAll(out, "\n", "\n  "), out != ""
}

// -V: pacman's banner, its ASCII art on the left of the text
func paintVersion(out string) (string, bool) {
	const art = 23 // columns the art takes
	ls := lines(strings.Trim(out, "\n"))
	for i, l := range ls {
		cut := min(art, len(l))
		text := l[cut:]
		if i == 0 {
			text = lipgloss.NewStyle().Bold(true).Render(text)
		}
		ls[i] = lipgloss.NewStyle().Foreground(current.warn).Render(l[:cut]) + text
	}
	return paintText(strings.Join(ls, "\n"))
}

// -Qi, -Si: "Key   : value" lines, the value running on over indented lines,
// one blank-line separated block per package.
var fieldRE = regexp.MustCompile(`^(\S[^:]*?) *: ?(.*)$`)

func paintInfo(out string) (string, bool) {
	var cards []string
	for _, block := range strings.Split(strings.Trim(out, "\n"), "\n\n") {
		var rows [][]string
		for _, l := range lines(block) {
			if m := fieldRE.FindStringSubmatch(l); m != nil {
				rows = append(rows, m[1:])
			} else if len(rows) > 0 {
				last := rows[len(rows)-1]
				last[1] = strings.TrimPrefix(last[1]+"\n"+strings.TrimSpace(l), "\n")
			} else {
				return "", false
			}
		}
		if len(rows) == 0 {
			return "", false
		}
		var card []string
		for i, r := range rows {
			style := lipgloss.NewStyle()
			if i == 0 {
				style = titleStyle
			} else if r[1] == "None" {
				style = dimStyle
			}
			name := "  " + style.Render(r[0])
			if room := lineWidth() - lipgloss.Width(name) - 2; !strings.Contains(r[1], "\n") && lipgloss.Width(r[1]) <= room {
				card = append(card, leader(name, style.Render(r[1])))
			} else {
				card = append(card, leader(name, ""), under(4, r[1]))
			}
		}
		cards = append(cards, strings.Join(card, "\n"))
	}
	return strings.Join(cards, "\n\n"), true
}

// -Ql, -Fl: "package /path/to/file", directories ending in "/"
func paintFiles(out string) (string, bool) {
	ls := lines(out)
	if len(ls) == 0 {
		return "", false
	}
	var roots []*node
	files := 0
	for _, l := range ls {
		pkg, path, ok := strings.Cut(l, " ")
		if !ok {
			return "", false
		}
		if len(roots) == 0 || roots[len(roots)-1].name != pkg {
			roots = append(roots, &node{name: pkg})
		}
		if !strings.HasSuffix(path, "/") {
			files++
		}
		roots[len(roots)-1].add(strings.SplitAfter(strings.TrimPrefix(path, "/"), "/"))
	}

	var trees []string
	for _, r := range roots {
		trees = append(trees, r.tree(titleStyle).
			Enumerator(tree.RoundedEnumerator).
			EnumeratorStyle(dimStyle).
			String())
	}
	return strings.Join(trees, "\n") + count(files, "file"), true
}

// node is a file or directory in a package's file list. The name of a
// directory ends in "/".
type node struct {
	name string
	kids []*node
}

// add hangs path under n, reusing the directories that are already there.
// pacman lists a directory before what is in it, so only the last kid can match.
func (n *node) add(path []string) {
	if len(path) == 0 || path[0] == "" {
		return
	}
	if len(n.kids) == 0 || n.kids[len(n.kids)-1].name != path[0] {
		n.kids = append(n.kids, &node{name: path[0]})
	}
	n.kids[len(n.kids)-1].add(path[1:])
}

func (n *node) tree(style lipgloss.Style) *tree.Tree {
	t := tree.Root(style.Render(n.name))
	for _, k := range n.kids {
		if strings.HasSuffix(k.name, "/") {
			t.Child(k.tree(dirStyle))
		} else {
			t.Child(k.name)
		}
	}
	return t
}

// opHelp says what each operation is for; pacman's own help does not.
var opHelp = map[string]string{
	"-h": "show this help, or an operation's options",
	"-V": "show the version",
	"-B": "build and install from a directory",
	"-G": "download build files",
	"-P": "show statistics, news and yay's configuration",
	"-W": "vote for AUR packages",
	"-Y": "search, choose and install",
	"-D": "change why a package is recorded as installed, check the database",
	"-F": "search the files of repository packages",
	"-Q": "ask about what is installed",
	"-R": "remove packages",
	"-S": "install, upgrade and search repository packages",
	"-T": "check whether dependencies are satisfied",
	"-U": "install package files",
}

var (
	// "    pacman {-S --sync}     [options] [package(s)]"
	helpOpRE = regexp.MustCompile(`^\s+\S+ \{(-\w) (--[\w-]+)\}\s*(.*)$`)
	// "  -o, --owns <file>    query the package that owns <file>", yay has no comma
	helpOptRE = regexp.MustCompile(`^\s+((?:-\w,? )?--[\w-]+(?: <[^>]+>)?)(?:\s+(\S.*))?$`)
)

// -h: a usage line, then either the operations or one operation's options,
// the description of an option sometimes running on over the next line.
func paintHelp(out string) (string, bool) {
	var usage, footer []string
	var ops, opts [][]string
	for _, l := range lines(out) {
		if op := helpOpRE.FindStringSubmatch(l); op != nil {
			ops = append(ops, []string{op[1] + ", " + op[2], op[3], opHelp[op[1]]})
		} else if opt := helpOptRE.FindStringSubmatch(l); opt != nil {
			if strings.HasPrefix(opt[1], "--") {
				opt[1] = "    " + opt[1] // line the long options up: "-y, --refresh"
			} else if opt[1][2] != ',' {
				opt[1] = opt[1][:2] + "," + opt[1][2:]
			}
			opts = append(opts, opt[1:])
		} else if indented := strings.TrimSpace(l); indented != l && len(opts) > 0 {
			last := opts[len(opts)-1]
			last[1] = strings.TrimSpace(last[1] + " " + indented)
		} else if strings.HasSuffix(l, ":") || l == "" {
			// a section title ("options:"): the table header says as much
		} else if len(ops)+len(opts) == 0 {
			usage = append(usage, lipgloss.NewStyle().Bold(true).Render("  "+l), "")
		} else {
			footer = append(footer, dimStyle.Render("  "+l))
		}
	}

	parts := usage
	if len(ops) > 0 {
		parts = append(parts, columns([]string{"Operation", "Arguments", "Does"}, ops), "")
	}
	if len(opts) > 0 {
		parts = append(parts, columns([]string{"Option", "Does"}, opts), "")
	}
	if len(ops)+len(opts) == 0 {
		return "", false
	}
	return strings.TrimRight(strings.Join(append(parts, footer...), "\n"), "\n"), true
}
