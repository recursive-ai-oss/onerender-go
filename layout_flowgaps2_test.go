package onerender

import "testing"

// With a width that overflows the containing block, an auto left margin
// counts as zero and the right margin takes the difference (CSS 2.2 section
// 10.3.3).
func TestOverconstrainedAutoLeftMarginIsZero(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="width:100px"><div id=i style="margin-left:auto;padding:0 10px;width:110px;height:10px"></div></div></body>`, 400, 100)
	if r := rectOf(t, p, "i"); r.X != 0 || r.W != 130 {
		t.Fatalf("box at x=%v width %v, want 0 and 130", r.X, r.W)
	}
}

// A float inside a box whose margins collapse through it, and whose own
// min-height keeps it from collapsing, starts where the collapsed margin of
// the children ends (CSS 2.2 section 8.3.1).
func TestFloatInMinHeightParentOfCollapsedThroughChildren(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="min-height:32px;margin:16px 0"><div style="margin-bottom:80px"><div id=f style="float:left">x</div></div></div></body>`, 400, 400)
	if r := rectOf(t, p, "f"); r.Y != 80 {
		t.Fatalf("float at y=%v, want 80", r.Y)
	}
}

// Clearance on a block counts the top margin of a table that is its first
// child as collapsed with its own, so the table starts at the block's edge.
func TestTableMarginAbsorbedByClearance(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="float:left;width:50px;height:100px"></div><div id=c style="clear:left"><table id=t style="margin-top:50px;border-spacing:0"><tr><td style="height:10px;padding:0">x</td></tr></table></div></body>`, 400, 400)
	if c, tb := rectOf(t, p, "c"), rectOf(t, p, "t"); tb.Y != c.Y || c.Y != 100 {
		t.Fatalf("block at y=%v, table at y=%v, want both 100", c.Y, tb.Y)
	}
}

// A font whose ascent and descent fill the em keeps unrounded metrics, so
// its square glyphs start at the top of the line box.
func TestEmFillingFontKeepsUnroundedBaseline(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=d style="font:16px/1em Ahem">X</div></body>`, 200, 100)
	var dl DisplayList
	p.Paint(&dl, PaintOptions{})
	for i, it := range dl.Items() {
		if it.Kind == ItemGlyphRun {
			if y := dl.RunOf(i).Origin[1]; y < 12.79 || y > 12.81 {
				t.Fatalf("baseline at %v, want 12.8", y)
			}
			return
		}
	}
	t.Fatal("no glyph run")
}
