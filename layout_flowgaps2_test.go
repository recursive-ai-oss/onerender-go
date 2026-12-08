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
	// With white space around the float the block has no line either.
	p = newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="min-height:32px;margin:16px 0">
 <div style="margin-bottom:80px">
  <div id=f style="float:left">x</div>
 </div>
</div></body>`, 400, 400)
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

// The over-constrained rule is for in-flow boxes: an absolutely positioned
// box solves an auto margin to a negative value (CSS 2.2 section 10.3.7).
func TestAbsoluteAutoLeftMarginMayBeNegative(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="position:relative;width:300px;height:50px"><div id=i style="position:absolute;left:100px;right:100px;width:100px;margin-left:auto;margin-right:100px;height:10px"></div></div></body>`, 400, 100)
	if r := rectOf(t, p, "i"); r.X != 0 {
		t.Fatalf("box at x=%v, want 0", r.X)
	}
}

// A block that clears a float adjoining its top margin goes just below the
// float, however large the margin: the margin would otherwise pull the float
// down with it, so clearance is negative (CSS 2.2 section 8.3.1).
func TestClearanceBelowAdjoiningFloatIgnoresLargeMargin(t *testing.T) {
	cases := map[string]string{
		"sibling":      `<div style="float:left;width:100px;height:50px"></div><div id=c style="clear:left;margin-top:200px;height:20px"></div>`,
		"throughbox":   `<div><div style="float:left;width:100px;height:50px"></div></div><div id=c style="clear:left;margin-top:400px;height:20px"></div>`,
		"formatting":   `<div><div style="float:left;width:100px;height:50px"></div><div id=c style="margin-top:300px;clear:left;overflow:hidden;width:100px;height:20px"></div></div>`,
		"nonadjoining": `<div style="float:left;width:100px;height:50px"></div><p style="margin:0;height:10px"></p><div id=c style="clear:left;margin-top:200px;height:20px"></div>`,
	}
	want := map[string]float64{"sibling": 50, "throughbox": 50, "formatting": 50}
	for name, body := range cases {
		p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;width:200px;line-height:0;font-size:0">`+body+`</body>`, 400, 800)
		got := rectOf(t, p, "c").Y
		if w, ok := want[name]; ok && got != w {
			t.Errorf("%s: block at y=%v, want %v", name, got, w)
		}
		if !ok2(want, name) && got < 200 {
			t.Errorf("%s: block at y=%v, a margin that does not adjoin the float still applies", name, got)
		}
	}
}

func ok2(m map[string]float64, k string) bool { _, ok := m[k]; return ok }

// The margin of an empty block that clears an adjoining float is absorbed by
// the clearance, so the box that holds both ends at the float's bottom.
func TestEmptyClearedBlockBesideAdjoiningFloat(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="width:100px"><div style="height:20px"></div><div id=w style="margin-bottom:20px"><div style="float:left;height:60px"></div><div id=c style="clear:both;margin-top:20px"></div></div><div id=n style="height:20px"></div></div></body>`, 400, 400)
	if w, n := rectOf(t, p, "w"), rectOf(t, p, "n"); w.H != 60 || n.Y != 100 {
		t.Fatalf("container height %v and next at %v, want 60 and 100", w.H, n.Y)
	}
}

// A block inside a relatively positioned inline box moves with it (CSS 2.2
// section 9.4.3).
func TestBlockInRelativeInlineMovesWithIt(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;font:10px/10px sans-serif"><div><span style="position:relative;top:30px">a<div id=d style="height:10px">b</div>c</span></div></body>`, 200, 200)
	if r := rectOf(t, p, "d"); r.Y != 40 {
		t.Fatalf("block at y=%v, want 40 (line 10 plus offset 30)", r.Y)
	}
}

// A float on an absolutely positioned box is ignored: its static position is
// that of an unfloated box (CSS 2.2 section 9.7).
func TestFloatIgnoredOnAbsoluteBox(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=a style="position:absolute;float:right;width:50px;height:20px"></div></body>`, 400, 100)
	if r := rectOf(t, p, "a"); r.X != 0 {
		t.Fatalf("box at x=%v, want 0", r.X)
	}
}

// The margins of first children nested under a cleared block collapse with
// its own before clearance is measured, so none of them shows below the float.
func TestClearanceAbsorbsNestedFirstChildMargins(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="float:left;width:50px;height:50px"></div><div id=c style="clear:left"><div style="margin-top:50px"><div style="margin-top:40px"><div id=d style="height:10px;margin-top:30px"></div></div></div></div></body>`, 400, 400)
	if r := rectOf(t, p, "d"); r.Y != 50 {
		t.Fatalf("innermost box at y=%v, want 50", r.Y)
	}
}

// A box that makes its own formatting context fits beside a float when its
// border box does: a margin on the side away from the float does not push it
// down.
func TestFormattingContextBesideFloatIgnoresFarMargin(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;width:100px"><div style="float:left;width:50px;height:100px"></div><div id=b style="overflow:hidden;margin-right:1px;width:50px;height:100px"></div></body>`, 400, 400)
	if r := rectOf(t, p, "b"); r.Y != 0 || r.X != 50 {
		t.Fatalf("box at %v,%v, want 50,0", r.X, r.Y)
	}
}

// A box that makes a formatting context and fits beside a float in a block
// the margins collapsed through pulls the float down with its margin.
func TestFormattingContextPullsAdjoiningFloat(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="overflow:hidden;width:200px"><div style="width:300px;margin-top:50px"><div><div id=f style="float:left;width:200px;height:10px"></div></div><div id=b style="margin-top:190px;overflow:hidden;width:100px;height:10px"></div></div></div></body>`, 400, 400)
	if r := rectOf(t, p, "f"); r.Y != 190 {
		t.Fatalf("float at y=%v, want 190", r.Y)
	}
	p = newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="overflow:hidden;width:200px"><div style="margin-top:190px"><div><div id=f style="float:left;width:100px;height:200px"></div></div><div id=b style="margin-top:-190px;overflow:hidden;width:100px;height:200px"></div></div></div></body>`, 400, 400)
	if r := rectOf(t, p, "f"); r.Y != 0 {
		t.Fatalf("float at y=%v, want 0", r.Y)
	}
}

// When the box does not fit beside the float it stays below it and the float
// keeps the position where the margins before it collapsed to.
func TestFormattingContextBelowAdjoiningFloatLeavesIt(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="overflow:hidden;width:200px"><div style="margin-top:50px"><div><div id=f style="float:left;width:150px;height:10px"></div></div><div id=b style="margin-top:20px;overflow:hidden;width:100px;height:10px"></div></div></div></body>`, 400, 400)
	if r := rectOf(t, p, "f"); r.Y != 50 {
		t.Fatalf("float at y=%v, want 50", r.Y)
	}
}

// A negative margin shrinks the margin box that has to fit beside a float, so
// a box pulled wider than its container by a negative margin still sits next
// to the float below an earlier one.
func TestNegativeMarginLetsFormattingContextFitBesideFloat(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="width:50px;margin-left:50px"><div style="float:right;clear:right;width:25px;height:50px"></div><div style="overflow:hidden;height:50px;margin-left:-50px"></div><div style="float:right;clear:right;width:25px;height:50px"></div><div id=b style="overflow:hidden;height:50px;margin-left:-50px;width:75px"></div></div></body>`, 400, 400)
	wantRect(t, p, "b", 0, 50, 75, 50)
}

// A float that lies outside the containing block does not push a wider float
// down (CSS 2.2 section 9.5.1 rule 3).
func TestFloatBesideForeignFloatOutsideContainingBlock(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="float:left;width:500px;height:500px"><div style="float:right;width:50px;height:300px"></div><div style="margin-right:100px"><div id=f style="float:left;width:425px;height:10px"></div></div></div></body>`, 800, 800)
	wantRect(t, p, "f", 0, 0, 425, 10)
}

// Floats that follow a float pushed below the line stay below it.
func TestLaterFloatsFollowFloatPushedBelowLine(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;width:100px;font-size:5px">H<div id=a style="width:100px;height:100px;float:left"></div><div id=b style="width:30px;height:30px;float:left"></div><div id=c style="width:30px;height:30px;float:right"></div></body>`, 800, 800)
	if r := rectOf(t, p, "a"); r.Y != 5 {
		t.Fatalf("a at y=%v, want 5", r.Y)
	}
	if r := rectOf(t, p, "b"); r.Y != 105 {
		t.Fatalf("b at y=%v, want 105", r.Y)
	}
	if r := rectOf(t, p, "c"); r.Y != 105 {
		t.Fatalf("c at y=%v, want 105", r.Y)
	}
}

// The same pull happens when the block the float sits in holds only white
// space, so its float was set by a line.
func TestFormattingContextPullsFloatInBlankBlock(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"> <div style="overflow:hidden;width:200px"> <div style="width:300px;margin-top:50px"> <div> <div id=f style="float:left;width:200px;height:10px"></div> </div> <div id=b style="margin-top:190px;overflow:hidden;width:100px;height:10px"></div> </div> </div></body>`, 400, 400)
	if r := rectOf(t, p, "f"); r.Y != 190 {
		t.Fatalf("float at y=%v, want 190", r.Y)
	}
	p = newTestPage(t, `<!DOCTYPE html><body style="margin:0"> <div style="overflow:hidden;width:200px"> <div style="margin-top:190px"> <div> <div id=f style="float:left;width:100px;height:200px"></div> </div> <div id=b style="margin-top:-190px;overflow:hidden;width:100px;height:200px"></div> </div> </div></body>`, 400, 400)
	if r := rectOf(t, p, "f"); r.Y != 0 {
		t.Fatalf("float at y=%v, want 0", r.Y)
	}
}

// A max-height that clips the content keeps the last child's bottom margin
// from collapsing with the box's own.
func TestMaxHeightSeparatesBottomMargin(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="width:100px;max-height:50px"><div style="height:51px;margin-bottom:10px"></div></div><div id=n style="height:50px"></div></body>`, 400, 400)
	wantRect(t, p, "n", 0, 50, 400, 50)
}

// A table's maximum height caps its specified height.
func TestTableMaxHeightCapsSpecifiedHeight(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=t style="display:table;height:288px;max-height:96px;width:96px;table-layout:fixed"><div style="display:table-row"><div style="display:table-cell"></div></div></div></body>`, 400, 400)
	wantRect(t, p, "t", 0, 0, 96, 96)
}

// An inline table whose cells hold no line boxes sits on the baseline with
// its bottom edge, however tall a minimum height made it.
func TestInlineTableMinHeightSitsOnBaseline(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="display:inline-table;min-height:96px;table-layout:fixed"><div style="display:table-row"><div id=c style="display:table-cell;width:96px"></div></div></div></body>`, 400, 400)
	wantRect(t, p, "c", 0, 0, 96, 96)
}

// A replaced element squeezed to zero in one direction still takes its
// proportions from its ratio when a minimum size stretches it.
func TestReplacedMinSizeFromZeroKeepsRatio(t *testing.T) {
	img := `data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='100' height='100'/>`
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div><img id=a src="`+img+`" style="height:auto;min-width:100px;width:0"></div><div><img id=b src="`+img+`" style="min-height:100px;height:0;width:auto"></div></body>`, 800, 800)
	for _, id := range []string{"a", "b"} {
		if r := rectOf(t, p, id); r.W != 100 || r.H != 100 {
			t.Fatalf("%s is %vx%v, want 100x100", id, r.W, r.H)
		}
	}
}

// A float waiting in a container whose first descendant has clearance sits at
// the start of the margin chain: clearance keeps the margins from collapsing
// with the container's.
func TestClearanceKeepsQueuedFloatAtChainStart(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=o style="width:100px;overflow:hidden"><div style="float:right;height:20px;width:50%"></div><div><div id=f style="float:left;height:100px;width:50%"></div><div><div id=c style="clear:right;height:80px;margin-top:16px"></div></div></div></div></body>`, 400, 400)
	wantRect(t, p, "f", 0, 0, 50, 100)
	wantRect(t, p, "c", 0, 20, 100, 80)
	wantRect(t, p, "o", 0, 0, 100, 100)
}

// A child that clears floats the margin chain carries it past has no
// clearance, so its margin collapses with its parent's.
func TestClearedChildPastFloatsCollapsesMargins(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="border-top:1px solid;width:100px"><div style="float:left;width:100px;height:50px"></div><div id=c style="clear:left;margin-top:25px"><div id=d style="height:50px;margin-top:150px"></div></div></div></body>`, 400, 400)
	wantRect(t, p, "c", 0, 151, 100, 50)
}

// The same through nested boxes that each clear a different side.
func TestNestedClearingBoxesPastFloatsKeepLargeMargin(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="float:left;width:50px;height:50px"></div><div style="float:right;width:50px;height:100px"></div><div style="width:100px;height:100px"><div style="height:15px;margin-bottom:20px"></div><div><div style="clear:left"><div style="clear:right"><div id=d style="margin-top:185px"></div></div></div></div></div></body>`, 400, 400)
	if r := rectOf(t, p, "d"); r.Y != 200 {
		t.Fatalf("d at y=%v, want 200", r.Y)
	}
}

// An empty cleared last child ends its parent at its own border edge.
func TestEmptyClearedLastChildEndsParentAtBorderEdge(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="padding-top:1px"><div style="float:left;width:50px;height:50px;border-top:50px solid"></div><div id=g style="width:100px"><div style="margin-bottom:49px"></div><div id=c style="clear:left;margin-top:98px"></div></div><div id=h style="width:100px;height:50px"></div></div></body>`, 400, 400)
	wantRect(t, p, "g", 0, 50, 100, 51)
	wantRect(t, p, "h", 0, 101, 100, 50)
}

// A cell with a height of its own aligns its content inside that height.
func TestCellWithHeightAlignsContentToBottom(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="font:20px/20px sans-serif"><div style="display:table"><div style="display:table-row"><div style="display:table-cell;height:96px;vertical-align:bottom;width:96px"><b id=x>X</b></div></div></div></div></body>`, 400, 400)
	if r := rectOf(t, p, "x"); r.Y < 70 {
		t.Fatalf("content at y=%v, want near the bottom of the 96px cell", r.Y)
	}
}

// Floats and out-of-flow boxes do not make a line of no height count as
// content for margin collapsing.
func TestOutOfFlowDoesNotStopCollapsingThroughZeroHeightLine(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;font-size:20px;line-height:0"><p id=a><span style="position:absolute"></span>Some</p><p id=b><span style="float:left"></span>Some</p><p id=c>Some</p></body>`, 400, 400)
	for _, id := range []string{"a", "b", "c"} {
		if r := rectOf(t, p, id); r.Y != 20 {
			t.Fatalf("%s at y=%v, want 20", id, r.Y)
		}
	}
}

// A formatting-context box that floats push below them does not carry its
// container down: the container still starts where its margins put it.
func TestBlockPushedBelowFloatsKeepsContainerTop(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=o style="height:300px;width:300px"><div id=b style="width:300px"><div style="float:left;height:150px;width:150px"></div><div id=v style="height:150px;width:200px;overflow:hidden"></div></div></div></body>`, 400, 400)
	wantRect(t, p, "b", 0, 0, 300, 300)
	wantRect(t, p, "v", 0, 150, 200, 150)
}

// Size containment sizes a fieldset as if it had no contents, its legend
// included.
func TestSizeContainedFieldsetIgnoresLegend(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><fieldset id=f style="contain:size;display:inline-block;border:none;padding:0"><legend>legend</legend>text</fieldset></body>`, 400, 400)
	if r := rectOf(t, p, "f"); r.W != 0 || r.H != 0 {
		t.Fatalf("fieldset is %vx%v, want 0x0", r.W, r.H)
	}
}

// A size-contained drop-down is as wide as one with no options.
func TestSizeContainedSelectSizesAsEmpty(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><select id=a style="contain:size"><option>A very long option label</option></select><br><select id=b></select></body>`, 400, 400)
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if a.W != b.W || a.H != b.H {
		t.Fatalf("contained select %vx%v, empty select %vx%v", a.W, a.H, b.W, b.H)
	}
}

// Paint containment on a table clips its content at its padding edge.
func TestPaintContainmentClipsTable(t *testing.T) {
	p := newTestPage(t, `<div style="display:table;table-layout:fixed;width:50px;contain:paint"><div style="display:table-cell"><div style="width:200px;height:20px;background:red"></div></div></div>`, 800, 600)
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemPushClipRect && near(it.Rect.W, 50) {
			return
		}
	}
	t.Error("no 50px wide clip around the contained table's content")
}

// An empty block that clears floats it does not reach still keeps the
// margin before it from collapsing with the margin after it.
func TestEmptyClearingBlockNotReachedKeepsMarginsApart(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;font:16px/20px sans-serif"><div style="float:left;width:20px;height:20px"></div><p style="margin:17px 0">one</p><p style="margin:17px 0">two</p><div style="clear:both"></div><div id=n style="margin-top:20px;height:5px"></div></body>`, 400, 400)
	if r := rectOf(t, p, "n"); r.Y != 111 {
		t.Fatalf("n at y=%v, want 111", r.Y)
	}
}
