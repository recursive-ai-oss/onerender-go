package render

import "testing"

// spanOfGreen returns the first and last column that has ink on row 50.
func spanOfGreen(t *testing.T, dir, css string) (int, int) {
	t.Helper()
	doc := `<style>html{margin:0;direction:` + dir + `}div{background:green;height:100px;position:absolute;top:0;writing-mode:vertical-lr;` + css + `}</style><div></div>`
	img := renderOpts(t, doc, Options{Width: 500, Height: 116})
	first, last := -1, -1
	for x := 0; x < 500; x++ {
		if px(img, x, 50) != [3]uint8{255, 255, 255} {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	return first, last
}

func TestVerticalAbsolutePercentWidthResolvesAgainstContainingBlock(t *testing.T) {
	// The physical width of a box in a vertical writing mode is its block
	// size: a percentage of it is a percentage of the containing block's
	// width, not of the room left after the left inset.
	for _, css := range []string{"left:60%;width:20%;right:auto", "left:300px;width:20%", "left:60%;width:20%;right:20%"} {
		if a, b := spanOfGreen(t, "ltr", css); a != 300 || b != 399 {
			t.Errorf("%s: ink %d..%d, want 300..399", css, a, b)
		}
	}
}

func TestVerticalAbsoluteOverConstrainedRTLIgnoresLeft(t *testing.T) {
	// CSS 2.2 section 10.3.7: over-constrained in a right-to-left containing
	// block, left is the inset that is ignored.
	if a, b := spanOfGreen(t, "rtl", "left:20%;width:20%;right:20%"); a != 300 || b != 399 {
		t.Errorf("ink %d..%d, want 300..399", a, b)
	}
}
