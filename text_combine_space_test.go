package onerender

import "testing"

// A combined cell is one upright character: the space inside "5 6" is no
// place to end the line, and the cell takes one em along the line.
func TestCombinedCellHoldsItsSpace(t *testing.T) {
	p, l := paintPage(t, `<html style="writing-mode:vertical-rl;font:20px Liberation Sans"><body style="margin:0"><div style="width:200px">あ<span id=s style="text-combine-upright:all;white-space:normal">5    6</span>い</div></body></html>`)
	if r := rectOf(t, p, "s"); r.H != 20 {
		t.Errorf("cell = %v, want one em (20) long", r)
	}
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemGlyphRun {
			if ids, _, _, _ := l.GlyphsOf(i); len(ids) == 3 && it.Rect.W > 25 && it.Rect.W < 30 {
				return
			}
		}
	}
	t.Error("the cell is not painted as one run of three glyphs")
}

// White space at the ends of an all cell is trimmed away as at the ends of a
// line: the cell is one em long whatever surrounds it.
func TestCombinedCellTrimsEdgeSpace(t *testing.T) {
	p := newTestPage(t, `<html style="writing-mode:vertical-rl;font:20px Liberation Sans"><body style="margin:0"><div style="width:200px">あ<span id=s style="text-combine-upright:all;white-space:normal">  12  </span>い</div><div style="width:200px">あ<span id=r style="text-combine-upright:all">12</span>い</div></body></html>`, 400, 400)
	s, r := rectOf(t, p, "s"), rectOf(t, p, "r")
	if s.H != r.H || s.H != 20 {
		t.Errorf("cell with edge spaces %v, without %v: want both one em long", s, r)
	}
}
