package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestParseYayArgs(t *testing.T) {
	yay := backend{name: "yay", opts: yayOptions, aur: true}
	tests := []struct {
		args  string
		live  bool
		paint string // flags of the command that paints it, "" if none does
	}{
		{"", true, ""},
		{"blender", true, ""},
		{"-Y blender", true, ""},
		{"-Yc", true, ""},
		{"-Syu --devel", true, ""},
		{"-Sua --answerdiff None", true, ""},
		{"-S --mflags --skipinteg foo", true, ""},
		{"-G yay", true, ""},
		{"-B .", true, ""},
		{"-Ssa kitty", false, "-Ss"},
		{"-Ss --repo kitty", false, "-Ss"},
		{"-Sia yay", false, "-Si"},
		{"-Qua", false, "-Qu"},
		{"-Ps", false, "-Ps"},
		{"-P --stats", false, "-Ps"},
		{"-Pw", false, ""},
		{"-Pg", false, ""},
		{"-Gp yay", false, ""},
		{"-W yay", false, ""},
		{"-Q", false, "-Q"},
	}
	for _, tt := range tests {
		in := parseArgs(strings.Fields(tt.args), yay.opts)
		if !in.ok {
			t.Errorf("%q: not understood", tt.args)
		}
		if got := yay.live(in); got != tt.live {
			t.Errorf("%q: live = %v, want %v", tt.args, got, tt.live)
		}
		paint := ""
		if c := route(in); c != nil && !yay.live(in) {
			paint = c.flags
		}
		if paint != tt.paint {
			t.Errorf("%q: painted by %q, want %q", tt.args, paint, tt.paint)
		}
	}
	// What is yay's alone is not understood of pacman, which then never gets sudo.
	for _, args := range []string{"-Ps", "-Sa foo", "-S --devel foo"} {
		if in := parseArgs(strings.Fields(args), pacmanOptions); in.ok {
			t.Errorf("%q: understood as pacman's", args)
		}
	}
}

func TestYaySearch(t *testing.T) {
	const out = "aur/old 1-1 (+0 0.00) [514d23h] (Orphaned) (Out-of-date: 2026-01-02) (Installed: 0.9-1)\n    An old thing\n" +
		"aur/code-bin 1.151.1-2 (+1718 8.52) [5d20h] \n    An editor\n" +
		"extra/kf 5-1 (19.7 MiB 81.9 MiB) [kf6 kde] (Installed)\n    A framework\n"
	got, ok := paintSearch(out)
	got = ansi.Strip(got)
	if !ok {
		t.Fatal("refused yay's output")
	}
	for _, l := range strings.Split(got, "\n") {
		if ansi.StringWidth(l) > 78 {
			t.Errorf("too wide: %q", l)
		}
	}
	for _, w := range []string{"orphaned, out-of-date 2026-01-02", "✓ 0.9-1", "+1718 8.52 5d20h", "19.7 MiB 81.9 MiB kf6 kde", "    An editor", "3 packages"} {
		if !strings.Contains(got, w) {
			t.Errorf("%q is missing from\n%s", w, got)
		}
	}
	if _, ok := paintSearch("aur/a 1-1 (+0 0.00) [1d] something new\n    x\n"); ok {
		t.Error("painted a mark it does not know")
	}
}

func TestYayStats(t *testing.T) {
	got, ok := paintStats("==> Yay version v13.1.1\n=====\n==> Total installed packages: 1875\n==> Size of pacman cache /var/cache/pacman/pkg/: 43.2 GiB\n=====\n==> Ten biggest packages:\ncuda: 6.0 GiB\n=====\n")
	d := func(n int) string { return strings.Repeat(".", n) }
	want := strings.Join([]string{
		"  Yay version v13.1.1 " + d(56),
		"  Total installed packages " + d(46) + " 1875",
		"  Size of pacman cache /var/cache/pacman/pkg/ " + d(23) + " 43.2 GiB",
		"",
		"  Ten biggest packages " + d(55),
		"  cuda " + d(63) + " 6.0 GiB",
	}, "\n")
	if got = ansi.Strip(got); !ok || got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if _, ok := paintStats("error: no\n"); ok {
		t.Error("painted an error")
	}
}

// The menu of `yay <word>` is painted as it comes, wherever the reads split it.
func TestYayMenu(t *testing.T) {
	const in = ":: looking\r\n2 aur/kitty-git 0.48-1 (+28 0.01) [139d21h] \r\n    A terminal\r\n" +
		"1 \x1b[1mextra\x1b[0m/kitty 0.51-1 (19.7 MiB 81.9 MiB) (Installed)\r\n    Another\r\n==> Packages to install\r\n    left alone\r\n==> "
	for size := 1; size <= len(in); size += 7 {
		var out bytes.Buffer
		repaint(&out, &slowly{[]byte(in), size})
		got := strings.Split(ansi.Strip(out.String()), "\r\n")
		d := func(n int) string { return strings.Repeat(".", n) }
		want := []string{
			":: looking",
			"    2  aur       kitty-git " + d(26) + " +28 0.01 139d21h  0.48-1",
			"       A terminal",
			"    1  extra     kitty " + d(26) + " 19.7 MiB 81.9 MiB  ✓  0.51-1",
			"       Another",
			"==> Packages to install",
			"    left alone",
			"==> ",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("read %d at a time: got\n%s\nwant\n%s", size, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// slowly reads size bytes at a time.
type slowly struct {
	left []byte
	size int
}

func (s *slowly) Read(p []byte) (int, error) {
	if len(s.left) == 0 {
		return 0, bytes.ErrTooLarge
	}
	n := copy(p[:min(s.size, len(p))], s.left)
	s.left = s.left[n:]
	return n, nil
}

// yay lists its operations and its options on one page.
func TestYayHelp(t *testing.T) {
	got, ok := paintHelp("Usage:\n    yay\n\noperations:\n    yay {-S --sync}     [options] [package(s)]\n\nIf none is given it is -Syu\nIf only targets are, -Y\n\nNew options:\n    -a --aur              Assume targets are from the AUR\n    --save                Causes the following options to be saved back to the\n                          config file when used\n")
	got = ansi.Strip(got)
	for _, want := range []string{"-S, --sync", "-a, --aur", "    --save", "back to the config file", "  If none is given it is -Syu\n  If only targets are, -Y"} {
		if !ok || !strings.Contains(strings.Join(strings.Fields(got), " "), strings.Join(strings.Fields(want), " ")) {
			t.Errorf("%q is missing from\n%s", want, got)
		}
	}
}
