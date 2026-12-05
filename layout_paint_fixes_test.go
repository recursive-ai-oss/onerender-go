package onerender

import "testing"

func TestPositionedMulticolColumnsPaintAfterTheirContainersBackground(t *testing.T) {
	// A column fragment shares its container's box. A positioned container
	// must not turn each column into a stacking context of its own: the
	// columns' text would then paint before the container's background and
	// be covered by it (CSS 2.2 Appendix E; CSS Multi-column 1 section 3).
	p := newTestPage(t, `<style>body{margin:0}.m{position:absolute;column-count:3;width:300px;padding:10px;overflow:hidden;background:#eee}</style>
<div class=m><div>one</div><div>two</div><div>three</div></div>`, 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	bg, firstText, runs := -1, -1, 0
	for i, it := range l.Items() {
		switch it.Kind {
		case ItemFillRect:
			if bg < 0 {
				bg = i
			}
		case ItemGlyphRun:
			runs++
			if firstText < 0 {
				firstText = i
			}
		}
	}
	if runs != 3 || bg < 0 || firstText < bg {
		t.Errorf("background at item %d, first of %d glyph runs at %d; the background must come first", bg, runs, firstText)
	}
}

func TestBalancedColumnsSplitAFloatTallerThanAColumn(t *testing.T) {
	// CSS Fragmentation 3 section 3.2: a float taller than a column breaks
	// across columns like any box, so balancing shares its height out
	// instead of making one column as tall as the float.
	p := newTestPage(t, `<style>body{margin:0}.m{columns:2;width:100px;gap:0;background:red}</style>
<div class=m id=m><div style="float:left;width:50px;height:180px;background:green" id=f></div><div id=s style="column-span:all;height:10px"></div></div>`, 800, 600)
	wantRect(t, p, "m", 0, 0, 100, 100)
	if rs := p.Rects(byID(t, p, "f")); len(rs) != 2 || !near(rs[0].H, 90) || !near(rs[1].H, 90) {
		t.Errorf("float pieces %v, want two of height 90", rs)
	}
	wantRect(t, p, "s", 0, 90, 100, 10)
}

func TestColumnBackgroundCoversACellThatSpansOnPastIt(t *testing.T) {
	// A cell belongs to the column it starts in; that column's background
	// covers the whole cell, not just the part over the column.
	p := newTestPage(t, `<style>body{margin:0}table{border-spacing:0}td{width:50px;height:20px;padding:0}col.g{background:#0f0}</style>
<table><col class=g><col><tr><td colspan=2 id=c></td></tr><tr><td></td><td></td></tr></table>`, 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	covered := false
	for _, it := range l.Items() {
		if it.Kind == ItemFillRect && it.Rect.W >= 99.5 {
			covered = true
		}
	}
	if !covered {
		t.Error("no background fill spans the colspan cell's 100px")
	}
}

func TestTableCellOfColumnsCarriesOnInTheNextOuterColumn(t *testing.T) {
	// CSS Multi-column 1 section 8: a nested container of columns takes the
	// room its outer column leaves and carries on in the next, a table cell
	// included. The cell has 50px of room in the first outer column and
	// the rest in the second.
	p := newTestPage(t, `<style>body{margin:0}</style>
<div style="columns:2;gap:0;column-fill:auto;width:100px;height:100px">
<div style="height:50px"></div>
<div id=c style="display:table-cell;columns:2;gap:0;width:50px"><div style="height:200px"></div></div>
<div id=l style="height:50px"></div></div>`, 800, 600)
	rs := p.Rects(byID(t, p, "c"))
	if len(rs) != 2 || !near(rs[0].H, 50) || !near(rs[1].H, 50) {
		t.Fatalf("cell pieces %v, want two of height 50", rs)
	}
	wantRect(t, p, "l", 50, 50, 50, 50)
}

func paintKinds(t *testing.T, p *Page) []Item {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	return l.Items()
}

func TestPaintContainmentClipsOverflow(t *testing.T) {
	// CSS Containment 2 section 3.3: a box with paint containment clips its
	// contents to its overflow clip edge, like overflow: clip.
	p := newTestPage(t, `<div style="contain:paint;width:50px;height:50px"><div style="width:200px;height:200px;background:red"></div></div>`, 800, 600)
	clipped := false
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemPushClipRect && near(it.Rect.W, 50) && near(it.Rect.H, 50) {
			clipped = true
		}
	}
	if !clipped {
		t.Error("no 50x50 clip around the contained box's content")
	}
}

func TestInlineSVGOverflowClipAxisAndMargin(t *testing.T) {
	// An svg whose author style leaves x visible and clips y spills only
	// along x; with paint containment and overflow-clip-margin both axes
	// are cut 10px outside the box (CSS Overflow 4 section 3.2).
	cases := []struct {
		css  string
		want Rect
	}{
		{"overflow-x:visible;overflow-y:clip", Rect{Y: 8, H: 100}},
		{"overflow:visible;contain:paint;overflow-clip-margin:10px", Rect{X: -2, Y: -2, W: 120, H: 120}},
	}
	for _, c := range cases {
		p := newTestPage(t, `<style>body{margin:8px}svg{width:100px;height:100px;`+c.css+`}</style><svg><rect width="150" height="150" fill="green"></rect></svg>`, 800, 600)
		var got Rect
		found := false
		for _, it := range paintKinds(t, p) {
			if it.Kind == ItemPushClipRect {
				got, found = it.Rect, true
			}
		}
		if !found {
			t.Errorf("%s: no clip", c.css)
			continue
		}
		if c.want.W == 0 {
			// Only the y extent is cut.
			if !near(got.Y, c.want.Y) || !near(got.H, c.want.H) {
				t.Errorf("%s: clip %v, want y %v h %v", c.css, got, c.want.Y, c.want.H)
			}
			continue
		}
		if !near(got.X+8, c.want.X+8) || !near(got.W, c.want.W) || !near(got.H, c.want.H) {
			t.Errorf("%s: clip %v, want %v", c.css, got, c.want)
		}
	}
}

func TestFirstLineColourReachesCurrentcolorBackgrounds(t *testing.T) {
	// CSS Pseudo-Elements 4 section 3.1: an inline box on the first line
	// inherits its colour from ::first-line, so currentcolor in its
	// background follows that colour and not the block's.
	p := newTestPage(t, `<style>body{margin:0;font:16px "Liberation Sans"}div{color:red}div::first-line{color:#008000}
span{background:linear-gradient(currentcolor,currentcolor)}</style><div><span>Green</span></div>`, 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range l.Items() {
		if it.Kind != ItemFillRect || it.Paint.Kind == PaintSolid {
			continue
		}
		found = true
		_, stops := l.GradientOf(it.Paint.Gradient)
		for _, s := range stops {
			if s.Color.R > 0.1 || s.Color.G < 0.4 {
				t.Errorf("gradient stop colour %v, want the first-line green", s.Color)
			}
		}
	}
	if !found {
		t.Fatal("no gradient fill")
	}
}
