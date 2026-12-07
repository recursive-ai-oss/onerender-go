package onerender

import (
	"math"
	"testing"
)

// inlineRects lists the border boxes, in document coordinates, of the inline
// box fragments of an element, in tree order.
func inlineRects(p *Page, id NodeID) []Rect {
	var out []Rect
	for _, fr := range p.fragIndex()[id] {
		if !fr.text && fr.f.Kind == FragInline {
			out = append(out, fr.r)
		}
	}
	return out
}

// firstRun returns the first glyph run of the first text fragment inside an
// element.
func firstRun(t *testing.T, p *Page, id NodeID) *GlyphRun {
	t.Helper()
	for _, fr := range p.fragIndex()[id] {
		if fr.f.Kind == FragText && len(fr.f.Runs) > 0 {
			return fr.f.Runs[0]
		}
	}
	// The text is a child node of the element.
	var walk func(f *Fragment) *GlyphRun
	walk = func(f *Fragment) *GlyphRun {
		if f.Kind == FragText && len(f.Runs) > 0 {
			return f.Runs[0]
		}
		for _, c := range f.Children {
			if r := walk(c); r != nil {
				return r
			}
		}
		return nil
	}
	for _, fr := range p.fragIndex()[id] {
		if r := walk(fr.f); r != nil {
			return r
		}
	}
	t.Fatal("no text run")
	return nil
}

// A box whose text is reordered apart by bidi has one fragment for each
// stretch, and its edges stay on the outer ones (CSS 2.2 section 9.10).
func TestBidiSplitsInlineBoxIntoStretches(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/1 serif"><p style="margin:0;white-space:pre"><span id=s style="border:5px solid;padding:0 4px">AB&#x202E;CD</span>EF&#x202C;GH</p></body>`, 400, 100)
	s := byID(t, p, "s")
	rs := inlineRects(p, s)
	if len(rs) != 2 {
		t.Fatalf("the span has %d fragments, want 2: %v", len(rs), rs)
	}
	if rs[0].X != 0 || rs[1].X < rs[0].X+rs[0].W+1 {
		t.Fatalf("stretches overlap or the first is not at the line start: %v", rs)
	}
	// The visual order is AB, FE, DC, GH: the box does not reach across FE.
	plain := newTestPage(t, `<body style="margin:0;font:16px/1 serif"><p style="margin:0;white-space:pre"><span id=s>ABCD</span></p></body>`, 400, 100)
	text := rectOf(t, plain, "s").W
	if got := rs[0].W + rs[1].W; math.Abs(got-(text+2*(5+4))) > 0.01 {
		t.Fatalf("the stretches are %.2f wide in all, want %.2f", got, text+18)
	}
}

// Bidi formatting characters take no room, so letter-spacing is not added
// for them (CSS Text 3 section 8).
func TestLetterSpacingSkipsBidiControls(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/1 serif;letter-spacing:10px;white-space:pre"><span id=a>a&#x202E;b</span><br><span id=b>ab</span></body>`, 400, 100)
	if wa, wb := rectOf(t, p, "a").W, rectOf(t, p, "b").W; math.Abs(wa-wb) > 0.01 {
		t.Fatalf("a span with a bidi control is %.2f wide, the same letters without it %.2f", wa, wb)
	}
}

// Paired characters are mirrored in a right-to-left run of Latin text, as
// under bidi-override (UAX 9 rule L4).
func TestMirrorsBracketsInOverriddenRuns(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/1 serif"><div id=o style="direction:rtl;unicode-bidi:bidi-override">a(</div><div id=n>)</div></body>`, 400, 100)
	o, n := firstRun(t, p, byID(t, p, "o")), firstRun(t, p, byID(t, p, "n"))
	if len(o.Glyphs) != 2 || o.Glyphs[0] != n.Glyphs[0] {
		t.Fatalf("the overridden '(' is glyph %v, want the glyph of ')' %v", o.Glyphs, n.Glyphs)
	}
}

// A block formatting context root contains the margin of an empty child that
// collapsed through itself (CSS 2.2 section 10.6.7).
func TestBFCRootContainsCollapsedThroughMargin(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=a style="overflow:hidden"><div style="margin:20px 0"></div></div><div id=b style="position:absolute;top:100px"><div style="margin:10px 0 25px"></div></div></body>`, 200, 200)
	if h := rectOf(t, p, "a").H; h != 20 {
		t.Fatalf("overflow:hidden box is %v tall, want 20", h)
	}
	if h := rectOf(t, p, "b").H; h != 25 {
		t.Fatalf("absolute box is %v tall, want 25", h)
	}
}

// A box all of whose margins collapse through it sits where the collapsed
// margin ends, so what is positioned inside it starts there.
func TestCollapsedThroughBoxPosition(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=r style="position:relative;margin-bottom:50px"><div id=c style="position:absolute;top:0;left:0;width:10px;height:10px"></div></div><div id=n style="height:10px"></div></body>`, 200, 200)
	if r, n := rectOf(t, p, "r"), rectOf(t, p, "n"); r.Y != n.Y {
		t.Fatalf("relative box at %v, the next sibling at %v", r.Y, n.Y)
	}
	if c, n := rectOf(t, p, "c"), rectOf(t, p, "n"); c.Y != n.Y {
		t.Fatalf("absolute child at %v, want %v", c.Y, n.Y)
	}
}

// A min-height smaller than the content leaves the last child's bottom margin
// collapsing; one that makes the box taller keeps it inside (CSS 2.2 section
// 8.3.1).
func TestMinHeightAndBottomMarginCollapse(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=p style="min-height:5px"><div style="height:30px;margin-bottom:50px"></div></div><div id=f style="height:50px"></div></body>`, 200, 300)
	if h, y := rectOf(t, p, "p").H, rectOf(t, p, "f").Y; h != 30 || y != 80 {
		t.Fatalf("parent %v tall and the next box at %v, want 30 and 80", h, y)
	}
	q := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=p style="min-height:200px"><div style="height:30px;margin-bottom:100px"></div><div id=m></div></div><div id=f style="height:50px"></div></body>`, 200, 400)
	if m, f := rectOf(t, q, "m").Y, rectOf(t, q, "f").Y; m != 130 || f != 200 {
		t.Fatalf("marker at %v and next box at %v, want 130 and 200", m, f)
	}
}

// content-visibility: hidden skips the contents and sizes the box as empty.
func TestContentVisibilityHidden(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=c style="content-visibility:hidden;width:100px"><div id=k style="height:50px"></div>text</div><div id=d style="content-visibility:auto;width:100px"><div id=m style="height:50px"></div></div></body>`, 300, 300)
	if h := rectOf(t, p, "c").H; h != 0 {
		t.Fatalf("hidden box is %v tall, want 0", h)
	}
	if _, ok := p.BoundingClientRect(byID(t, p, "k")); ok {
		t.Fatal("a child of the hidden box has a box")
	}
	if h := rectOf(t, p, "d").H; h != 50 {
		t.Fatalf("auto box is %v tall, want 50", h)
	}
}

// A size-contained scroll container is as big as an empty one: its scrollbar
// gutters stay (CSS Overflow 3 section 3.4).
func TestSizeContainmentKeepsScrollbarGutters(t *testing.T) {
	p := NewPage(Options{Width: 300, Height: 300, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><div id=a style="contain:size;overflow:scroll;width:100px"><div style="height:80px"></div></div><div id=b style="overflow:scroll;width:100px"></div></body>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if b.H == 0 || a.H != b.H {
		t.Fatalf("contained scroller is %v tall, an empty one %v", a.H, b.H)
	}
}

// A size-contained grid is as big as its declared tracks: it ignores its items.
func TestSizeContainedGridUsesDeclaredTracks(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=g style="position:absolute;contain:size;display:grid;gap:20px;grid-template-columns:auto 80px;grid-template-rows:40px 40px;font-size:60px">&nbsp;</div></body>`, 400, 400)
	if r := rectOf(t, p, "g"); r.W != 100 || r.H != 100 {
		t.Fatalf("grid is %vx%v, want 100x100", r.W, r.H)
	}
}

// An inline box that opens before reordering moves its text away makes one
// stretch around its text, not one spanning the text in between (CSS Writing
// Modes 4 section 2.1 on inline boxes split by bidi reordering).
func TestReorderedOpeningDoesNotWidenInlineBox(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/1 serif"><div style="width:160px;direction:rtl">XX <span id=r>XXXX<br>XXXXX</span></div></body>`, 600, 300)
	rs := inlineRects(p, byID(t, p, "r"))
	plain := newTestPage(t, `<body style="margin:0;font:20px/1 serif"><div style="width:300px"><span id=r>XXXX</span></div></body>`, 600, 300)
	want := rectOf(t, plain, "r").W
	if len(rs) != 2 || math.Abs(rs[0].W-want) > 0.01 {
		t.Fatalf("span rects %v, want two, the first of width %.2f", rs, want)
	}
}

// Floats inside a box whose margins collapse through it, itself inside such
// a box, start at the end of the collapsed margin and not below it (CSS 2.2
// section 8.3.1).
func TestFloatsInNestedCollapsedThroughBoxes(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:8px;font:16px serif"><p style="margin:16px 0"><span id=l style="position:relative;float:left">Lorem</span></p></body>`, 800, 600)
	if r := rectOf(t, p, "l"); r.Y != 16 {
		t.Fatalf("float at y=%v, want 16", r.Y)
	}
}

// A multi-column container that is a block formatting root still lays its
// spanning headings out against each other: the margin that collapses through
// a nested wrapper belongs to the columns' flow, not to the container's end
// (CSS Multi-column 1 section 6.1).
func TestMulticolSpannerMarginsBesideNestedWrapper(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><html><head><style>
 #m{border:solid 1em gray;font:20px/1 serif;overflow:hidden;width:160px;column-count:4;column-gap:0}
 h4,#c{font:inherit;margin:1em 0}
 #c{margin:1em 0 0} h4{width:220px;column-span:all}
 </style></head><body><div id=m>na vy na vy na vy na vy <h4 id=f>black</h4><div id=c><h4 id=n>black</h4></div>na vy na vy na vy na vy</div></body></html>`, 800, 600)
	if r := rectOf(t, p, "m"); r.H != 240 {
		t.Fatalf("container height %v, want 240", r.H)
	}
}

// An outside marker of a list item with block children sits against the
// border edge, not the padding edge, so padding moves the content and not the
// marker; with a first line of text it follows the line (CSS Lists 3 section
// 3.1).
func TestOutsideMarkerAgainstBorderEdgeWithBlockChildren(t *testing.T) {
	p := regressPage(t, `<ul style="margin:0;padding:0"><li id=a style="padding-left:50px;border-left:10px solid"><div style="height:20px">x</div></li><li id=b style="padding-left:50px">x</li></ul>`, 400, 300)
	a, b := firstChildBox(t, p, "a"), firstChildBox(t, p, "b")
	if !near(b.X-a.X, 50) {
		t.Errorf("marker offsets differ by %v, want 50 (block children: border edge; text: content edge)", b.X-a.X)
	}
}

// An empty block whose margins collapse through it sits at its own top
// margin edge, not where the collapsed margin ends; the next sibling is the
// one that starts after it.
func TestEmptyThroughBlockSitsAtItsTopMargin(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="height:10px"></div><div id=e style="margin:20px 0 30px"></div><div id=n style="height:10px"></div></body>`, 200, 200)
	if e, n := rectOf(t, p, "e"), rectOf(t, p, "n"); e.Y != 30 || n.Y != 40 {
		t.Fatalf("empty block at %v and the next at %v, want 30 and 40", e.Y, n.Y)
	}
}

// An element hidden until found keeps its size (it is not size-contained).
func TestHiddenUntilFoundKeepsItsHeight(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=f hidden="until-found">found</div></body>`, 200, 200)
	if r := rectOf(t, p, "f"); r.H == 0 {
		t.Fatalf("hidden=until-found element has no height")
	}
}
