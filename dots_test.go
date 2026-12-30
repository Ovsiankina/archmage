package main

import (
	"math/bits"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// lit counts the dots of a bar drawn without color, where only lit ones show.
func lit(bar string) int {
	n := 0
	for _, r := range ansi.Strip(bar) {
		n += bits.OnesCount32(uint32(r - 0x2800))
	}
	return n
}

func TestDots(t *testing.T) {
	profile := lipgloss.Writer.Profile
	defer func() { lipgloss.Writer.Profile = profile }()

	lipgloss.Writer.Profile = colorprofile.ASCII
	if got := lit(dots(20, 0)); got != 0 {
		t.Errorf("%d dots lit at 0%%", got)
	}
	if got := lit(dots(20, 1)); got != 20*8 {
		t.Errorf("%d dots lit at 100%%, want all %d", got, 20*8)
	}
	for pct, before := 1, 0; pct <= 100; pct++ {
		n := lit(dots(20, float64(pct)/100))
		if n < before {
			t.Errorf("fewer dots at %d%% than before it", pct)
		}
		before = n
	}

	// In color the dots that are not lit show too, and tell the bar's length.
	lipgloss.Writer.Profile = colorprofile.TrueColor
	for _, width := range []int{1, 3, 80} {
		for _, v := range []float64{0, 0.5, 1} {
			got := ansi.Strip(dots(width, v))
			if ansi.StringWidth(got) != width || strings.ContainsRune(got, 0x2800) {
				t.Errorf("dots(%d, %v) = %q", width, v, got)
			}
		}
	}
}

// A dotted bar takes the place of pacman's like the gradient does.
func TestRestyleWithDots(t *testing.T) {
	th := builtin
	th.bar = "dots"
	setTheme(th)
	defer setTheme(builtin)

	const in = " vim [####----]  50%\r"
	got := ansi.Strip(string(restyle([]byte(in), true)))
	if !strings.ContainsRune(got, '⣿') || ansi.StringWidth(got) != ansi.StringWidth(in) {
		t.Errorf("restyle(%q) = %q", in, got)
	}
}
