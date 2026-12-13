package onerender

import "testing"

// A press on blank space beside the end of a line puts the caret at the end of
// that line, in the block whose text is there, in a column of stacked blocks
// whose parent has no height of its own (an absolutely positioned one).
func TestBlankPressStaysInBlockWhoseTextIsUnder(t *testing.T) {
	const src = `<!doctype html><body style="margin:0"><div style="position:absolute;left:10px;top:10px;width:300px"><div>first block text</div><div style="margin-top:20px">second block</div><div>third</div></div>`
	p := dprPage(t, src, 1)
	for _, c := range []struct {
		x, y float64
		text string
		off  int
	}{{250, 18, "first block text", 16}, {250, 28, "first block text", 16}, {250, 58, "second block", 12}, {250, 70, "third", 5}, {5, 18, "first block text", 0}} {
		p.Pointer(PointerInput{Action: PointerDown, X: c.x, Y: c.y})
		p.Pointer(PointerInput{Action: PointerUp, X: c.x, Y: c.y})
		_, f, ok := p.Selection()
		if !ok || p.Tree().Text(f.Node) != c.text || f.Offset != c.off {
			t.Errorf("press at %v,%v: caret in %q at %d (ok %v), want %q at %d", c.x, c.y, p.Tree().Text(f.Node), f.Offset, ok, c.text, c.off)
		}
	}
}
