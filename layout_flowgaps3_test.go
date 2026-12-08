package onerender

import "testing"

// A block-level replaced element must not overlap floats in its formatting
// context: it goes beside them when it fits (CSS 2.2 section 9.5).
func TestBlockReplacedSitsBesideFloat(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="width:200px"><div id=f style="float:left;width:50px;height:50px"></div><img id=i style="display:block;border:10px solid white;width:50px;height:50px"></div></body>`, 400, 400)
	if r := rectOf(t, p, "i"); r.X != 50 || r.Y != 0 {
		t.Fatalf("image at %v,%v, want 50,0", r.X, r.Y)
	}
	p = newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="width:100px"><div id=f style="float:left;width:50px;height:50px"></div><img id=i style="display:block;width:80px;height:20px"></div></body>`, 400, 400)
	if r := rectOf(t, p, "i"); r.X != 0 || r.Y != 50 {
		t.Fatalf("image that does not fit at %v,%v, want 0,50", r.X, r.Y)
	}
}

// An auto-width box that makes a formatting context first takes the room at
// its top edge. When its height then makes it overlap a float that starts
// lower, it is laid out again in the narrower room (CSS 2.2 section 9.5).
func TestBFCBoxNarrowsToFloatsBelowItsTop(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="overflow:hidden"><div style="width:300px;height:100px;margin-left:-200px"><div style="float:left;clear:left;width:100px;height:25px"></div><div style="float:left;clear:left;width:200px;height:25px"></div><div id=bfc style="overflow:hidden"><div style="float:left;width:100px;height:50px"></div><div style="float:left;width:100px;height:50px"></div></div></div></div></body>`, 800, 400)
	if r := rectOf(t, p, "bfc"); r.X != 0 || r.W != 100 || r.H != 100 {
		t.Fatalf("box %v, want x=0 w=100 h=100", r)
	}
}

// A box of another width that makes a formatting context goes below floats
// that would overlap it further down its height.
func TestSizedBFCBoxMovesBelowLowerFloats(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="width:400px"><div style="float:right;width:200px;height:100px"></div><div style="float:left;width:250px;height:100px"></div><div id=c style="display:flow-root;width:fit-content;contain:inline-size"><div style="height:150px"></div></div></div></body>`, 800, 600)
	if r := rectOf(t, p, "c"); r.Y != 100 {
		t.Fatalf("box at y=%v, want 100", r.Y)
	}
}

// Clearance absorbs the top margin of an empty block that clears an adjoining
// float; its bottom margin collapses with what follows, which starts at the
// larger of the float's bottom edge and that margin.
func TestEmptyClearedBlockMarginsCollapseThroughAbsorbedClearance(t *testing.T) {
	html := func(after string) string {
		return `<!DOCTYPE html><body style="margin:0"><div style="width:128px"><div style="float:left;width:64px;height:64px"></div><div style="clear:left;margin:32px 0"> </div><div id=b style="margin:` + after + `;border-top:32px solid"> </div></div></body>`
	}
	for after, want := range map[string]float64{"16px 0 0": 64, "100px 0 0": 100} {
		p := newTestPage(t, html(after), 400, 400)
		if r := rectOf(t, p, "b"); r.Y != want {
			t.Fatalf("margin %s: next box at y=%v, want %v", after, r.Y, want)
		}
	}
}

// A column with a width of its own gives the cells that name none that
// preferred width, however long their text is on one line.
func TestColumnWidthSetsPreferredWidthOfAutoCells(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><style>table{border-spacing:0}td{padding:0}</style><body style="margin:0"><table><col><col style="width:80px"><tr><td id=a>x</td><td id=b>Filler Text Filler Text Filler Text Filler Text</td></tr></table></body>`, 800, 400)
	if r := rectOf(t, p, "b"); r.W != 80 {
		t.Fatalf("cell width %v, want 80", r.W)
	}
}

// A cell stretched by its row places the absolutely positioned boxes it
// contains against the height the row gave it.
func TestStretchedCellPlacesAbsoluteBoxesAgainstUsedHeight(t *testing.T) {
	for _, cb := range []string{"contain:layout", "position:relative"} {
		p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=c style="display:table-cell;`+cb+`;width:100px;height:100px"><div id=a style="position:absolute;bottom:0;right:0;width:100px;height:100px"></div></div></body>`, 300, 300)
		if r := rectOf(t, p, "a"); r.Y != 0 {
			t.Fatalf("%s: box at y=%v, want 0", cb, r.Y)
		}
	}
}

// Style containment scopes counters: increments inside the box do not reach
// the counters outside it, whether it is contain: content or strict.
func TestContentAndStrictContainmentScopeCounters(t *testing.T) {
	for _, v := range []string{"content", "strict"} {
		p := newTestPage(t, `<!DOCTYPE html><style>body{counter-reset:c 17}#cc{contain:`+v+`;height:100px;width:100px}#cc div{counter-increment:c 4}#r::after{content:counter(c)}</style><body><div id=cc><div></div><div></div></div><div id=r></div>`, 400, 400)
		var dl DisplayList
		p.Paint(&dl, PaintOptions{})
		got := ""
		for i, it := range dl.Items() {
			if it.Kind == ItemGlyphRun {
				got += dl.RunOf(i).Text
			}
		}
		if got != "17" {
			t.Fatalf("contain:%s: counter shows %q, want 17", v, got)
		}
	}
}

// contain is not animatable: a keyframe that names it changes nothing.
func TestContainIsNotAnimated(t *testing.T) {
	src := `<style>@keyframes k{from{contain:none}} #a{position:absolute;contain:strict;border:50px solid;animation:k 1s paused;font-size:100px}</style><div id=a>&nbsp;</div>`
	p := animTestPage(t, src)
	p.SetTime(0)
	p.Layout()
	if r := rectOf(t, p, "a"); r.W != 100 || r.H != 100 {
		t.Fatalf("box %vx%v, want 100x100", r.W, r.H)
	}
}

// Inline-size containment in a vertical writing mode takes its intrinsic
// size from contain-intrinsic-inline-size, which is the physical height.
func TestVerticalInlineSizeContainmentUsesIntrinsicInlineSize(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=b style="contain:inline-size;height:fit-content;width:100px;contain-intrinsic-inline-size:50px;writing-mode:vertical-rl"><div style="display:inline-block;height:35px"></div><div style="display:inline-block;height:35px"></div></div></body>`, 800, 600)
	if r := rectOf(t, p, "b"); r.H != 50 {
		t.Fatalf("height %v, want 50", r.H)
	}
}

// will-change: contain makes a stacking context, so a positioned box with a
// high z-index inside it cannot rise above a sibling outside.
func TestWillChangeContainMakesStackingContext(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><style>div{width:100px;height:100px}#front{position:absolute;z-index:10;background:green}#back{will-change:contain}#n{position:absolute;z-index:1000;background:red}</style><div id=front></div><div id=back><div id=n></div></div>`, 300, 300)
	var dl DisplayList
	p.Paint(&dl, PaintOptions{})
	front, n := -1, -1
	fn, nn := byID(t, p, "front"), byID(t, p, "n")
	for i, it := range dl.Items() {
		if it.Node == fn && front < 0 {
			front = i
		}
		if it.Node == nn && n < 0 {
			n = i
		}
	}
	if front < 0 || n < 0 {
		t.Fatalf("missing items: front %d, inner %d", front, n)
	}
	if n > front {
		t.Fatalf("inner box paints after the front box (%d > %d)", n, front)
	}
}

// A large top margin on an empty block that clears an adjoining float does
// not carry past the float: the block ends at the float's bottom edge.
func TestEmptyClearedBlockLargeTopMarginIsAbsorbed(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="width:100px"><div style="float:left;width:100px;height:50px"></div><div style="clear:left;margin-top:200px"></div></div><div id=n style="height:50px"></div></body>`, 400, 400)
	if r := rectOf(t, p, "n"); r.Y != 50 {
		t.Fatalf("next box at y=%v, want 50", r.Y)
	}
}
