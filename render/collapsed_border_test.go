package render

import "testing"

// A one-pixel border between collapsed table cells is one pixel wide: both
// cells draw the same line, centred on the grid line between them.
func TestCollapsedOnePixelBordersStayOnePixel(t *testing.T) {
	im, err := HTML(`<body style="margin:0"><table style="border-collapse:collapse;width:100%"><tr><td style="border:1px solid black;padding:0">a</td></tr><tr><td style="border:1px solid black;padding:0">b</td></tr></table>`, "", Options{Width: 100, Height: 60})
	if err != nil {
		t.Fatal(err)
	}
	dark := func(x, y int) bool { return im.NRGBAAt(x, y).R < 128 }
	// Down the left edge of the table no more than the first column is dark.
	if !dark(0, 10) || dark(1, 10) {
		t.Fatalf("left edge: x=0 dark=%v, x=1 dark=%v; want one pixel", dark(0, 10), dark(1, 10))
	}
	// Along column 50 the lines between the cells are single rows.
	run, longest := 0, 0
	for y := 0; y < 60; y++ {
		if dark(50, y) {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	if longest != 1 {
		t.Fatalf("longest dark run along a column is %d pixels, want 1", longest)
	}
}
