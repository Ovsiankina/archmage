package main

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

const (
	ragged = 5  // how many columns of dots the edge of a bar is spread over
	fade   = 14 // over how many more the dots past it go from accent to empty
)

// brailleDot is the bit of each dot in a braille character, by row and column.
var brailleDot = [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// dots draws a bar as four rows of dots, 2 by 4 to a cell. Each dot is lit at a
// value of its own, so the bar grows dot by dot behind a ragged edge.
func dots(width int, v float64) string {
	colors := lipgloss.Blend1D(fade+1, current.accent, current.empty)
	edge := v * float64(2*width+ragged)

	var b strings.Builder
	for cell := range width {
		var lit rune
		var past float64 // how far the dots of this cell are past the edge, on average
		for y, row := range brailleDot {
			for i, bit := range row {
				x := float64(2*cell + i)
				noise := math.Sin(x*12.9+float64(y)*78.2) * 43758.5
				key := x + ragged*(noise-math.Floor(noise))
				if key < edge {
					lit |= bit
				}
				past += (key - edge) / 8
			}
		}

		// A cell has one color, so one with lit dots shows only those.
		step, glyph := 0, lit
		if lit == 0 && lipgloss.Writer.Profile > colorprofile.ASCII {
			// Without color these would look lit, and every bar full.
			step, glyph = min(int((past+ragged)/(fade+ragged)*fade), fade), 0xFF
		}
		b.WriteString(lipgloss.NewStyle().Foreground(colors[step]).Render(string(0x2800 + glyph)))
	}
	return b.String()
}
