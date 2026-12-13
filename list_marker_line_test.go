package onerender

import "testing"

// A list item that starts with text and then holds a block keeps its outside
// marker on the first line, so a border moves the marker with the text; it is
// the same as for an item with only a line (CSS Lists 3 section 3.1).
func TestOutsideMarkerFollowsFirstLineBeforeBlock(t *testing.T) {
	p := regressPage(t, `<ul style="margin:0;padding:0"><li id=a style="border-left:10px solid">B<div>x</div></li><li id=b style="border-left:10px solid">B</li></ul>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var xs []float64
	for _, it := range l.All() {
		if it.Kind == ItemFillRoundedRect {
			xs = append(xs, it.Rect.X)
		}
	}
	if len(xs) != 2 || xs[0] != xs[1] {
		t.Fatalf("marker x positions = %v, want two equal", xs)
	}
}

// A plaintext list item in a right-to-left list keeps its start edge on the
// right although its text is left to right: the marker is part of the line.
func TestPlaintextListItemAlignsByBlockDirection(t *testing.T) {
	p := regressPage(t, `<ul dir=rtl style="margin:0;padding:0;width:200px"><li style="unicode-bidi:plaintext">text</li></ul>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for i, it := range l.All() {
		if it.Kind == ItemGlyphRun {
			found = true
			if it.Rect.X < 100 {
				t.Errorf("run %d at x=%v, want it against the right edge", i, it.Rect.X)
			}
		}
	}
	if !found {
		t.Fatal("no text painted")
	}
}
