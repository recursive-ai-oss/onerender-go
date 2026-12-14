package onerender

import (
	"math"
	"testing"
)

// The text inside a control is drawn with its baseline on a whole device
// pixel, as browsers do, where the control's box leaves it at a fraction (a
// time field's text sits at 12.4px); text of the document in a font with
// whole-pixel metrics sits on a whole pixel as well.
func TestControlTextBaselineIsAWholePixel(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:16px/20px "Liberation Sans"}input{display:block;margin:8px;font:16px 'Liberation Sans'}</style><input type="time" value="13:45"><div style="margin:10.4px 8px">13:45</div>`, 200, 120)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var ys []float64
	for i, it := range l.All() {
		if it.Kind == ItemGlyphRun {
			ys = append(ys, l.RunOf(i).Origin[1])
		}
	}
	if len(ys) < 4 {
		t.Fatalf("%d glyph runs, want the time fields and a line of text", len(ys))
	}
	for _, y := range ys[:len(ys)-1] {
		if y != math.Round(y) {
			t.Errorf("a control's baseline at %v, want a whole pixel", y)
		}
	}
	if y := ys[len(ys)-1]; y != math.Round(y) {
		t.Errorf("the document's text baseline at %v, want a whole pixel", y)
	}
}
