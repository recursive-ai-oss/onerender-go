package onerender

import (
	"math"
	"strings"
	"testing"
)

// paintPage lays src out at 800 by 600 and paints it.
func paintPage(tb testing.TB, src string) (*Page, *DisplayList) {
	tb.Helper()
	p := newTestPage(tb, src, 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		tb.Fatal(err)
	}
	if err := l.Validate(); err != nil {
		tb.Fatal(err)
	}
	return p, l
}

// itemsOf returns the indexes of the items of a kind painted for an element.
func itemsOf(p *Page, l *DisplayList, id string, kind ItemKind) []int {
	n := byIDNoFail(p, id)
	var out []int
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == kind && it.Node == n {
			out = append(out, i)
		}
	}
	return out
}

func byIDNoFail(p *Page, id string) NodeID {
	t := p.Tree()
	var found NodeID = NoNode
	for i := range t.nodes {
		if v, ok := t.Attr(NodeID(i), "id"); ok && v == id && !t.nodes[i].removed {
			found = NodeID(i)
			break
		}
	}
	return found
}

func rectNear(a, b Rect) bool {
	return near(a.X, b.X) && near(a.Y, b.Y) && near(a.W, b.W) && near(a.H, b.H)
}

// The shape of a disc, circle or square marker is as big as a third of the
// ascent and sits beside the first line (list-style-type symbols draw as
// shapes, not text).
func TestPaintSymbolMarkers(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><ul id=u style="margin:0;padding:0 0 0 40px;font:20px/30px Liberation Sans;color:#036">
<li id=a style="list-style-type:disc;height:30px"></li><li id=b style="list-style-type:circle;height:30px"></li><li id=c style="list-style-type:square;height:30px"></li></ul>`)
	var disc, ring, square int = -1, -1, -1
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		pn, which := p.Tree().PseudoOf(it.Node)
		if which != PseudoMarker {
			continue
		}
		switch {
		case it.Kind == ItemFillRoundedRect && pn == byIDNoFail(p, "a"):
			disc = i
		case it.Kind == ItemBorder && pn == byIDNoFail(p, "b"):
			ring = i
		case it.Kind == ItemFillRect && pn == byIDNoFail(p, "c"):
			square = i
		}
	}
	if disc < 0 || ring < 0 || square < 0 {
		t.Fatalf("shapes: disc %d, circle %d, square %d", disc, ring, square)
	}
	if r := l.Item(disc).Rect; !rectNear(r, Rect{21, 13, 6, 6}) {
		t.Errorf("disc = %v, want {21 13 6 6}", r)
	}
	if r := l.Item(square).Rect; !rectNear(r, Rect{21, 73, 6, 6}) {
		t.Errorf("square = %v, want {21 73 6 6}", r)
	}
	if r := l.Item(ring).Rect; r.W < 6 || r.W > 8 || !near(r.W, r.H) {
		t.Errorf("circle = %v, want a square of about 7 px", r)
	}
}

func TestPaintColumnRulesSitInTheGaps(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=m style="position:absolute;left:20px;top:20px;width:300px;height:60px;column-count:2;column-gap:20px;column-rule:4px solid #c00"><div style="height:100px"></div></div>`)
	rects := itemsOf(p, l, "m", ItemFillRect)
	found := false
	for _, i := range rects {
		if rectNear(l.Item(i).Rect, Rect{168, 20, 4, 60}) {
			found = true
		}
	}
	if !found {
		t.Fatalf("no rule at {168 20 4 60} among %d rectangles of the container", len(rects))
	}
	// no rule beside an empty column
	_, l2 := paintPage(t, `<body style="margin:0"><div id=m style="position:absolute;left:20px;top:20px;width:300px;height:100px;column-fill:auto;column-count:3;column-rule:4px solid #c00"><div style="height:10px"></div></div>`)
	for i := 0; i < l2.Len(); i++ {
		if it := l2.Item(i); it.Kind == ItemFillRect && it.Rect.W == 4 {
			t.Fatalf("rule %v beside an empty column", it.Rect)
		}
	}
}

func TestPaintEllipsisReplacesTheEnd(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=e style="width:120px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;font:20px/26px Liberation Sans">Long text that must be cut</div>`)
	var texts []string
	var right float64
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		if it.Kind != ItemGlyphRun || it.Node == NoNode {
			continue
		}
		texts = append(texts, l.RunOf(i).Text)
		right = math.Max(right, it.Local.X+it.Local.W)
	}
	if len(texts) == 0 || texts[len(texts)-1] != "\u2026" {
		t.Fatalf("runs %q, want the last to be the ellipsis", texts)
	}
	if right > 120+0.5 {
		t.Errorf("text reaches %v, past the 120 px box", right)
	}
	_ = p
	// a string value replaces the end as well; clip leaves the text whole
	_, l = paintPage(t, `<body style="margin:0"><div style="width:120px;overflow:hidden;white-space:nowrap;text-overflow:clip;font:20px/26px Liberation Sans">Long text that must be cut</div>`)
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind == ItemGlyphRun && strings.Contains(l.RunOf(i).Text, "\u2026") {
			t.Fatal("text-overflow: clip drew an ellipsis")
		}
	}
}

func TestPaintCollapsedBordersCenterOnTheGridLine(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><table id=t style="position:absolute;left:20px;top:20px;border-collapse:collapse"><tr><td id=c style="width:60px;height:30px;border:6px solid #090"></td></tr></table>`)
	// the cell paints the whole border as one ring centred on the edges of
	// its box: 3 px inside it and, on the table's edge, 3 px outside
	bs := itemsOf(p, l, "c", ItemBorder)
	if len(bs) != 1 {
		t.Fatalf("%d border items for the cell, want 1 (the ring centred on its box)", len(bs))
	}
	ring := l.Item(bs[0])
	if w := l.BorderOf(bs[0]).Sides[EdgeLeft].Width; !near(w, 6) {
		t.Errorf("ring is %v wide, want the whole 6", w)
	}
	if !near(ring.Rect.X, 20) || !near(ring.Rect.Y, 20) {
		t.Errorf("ring starts at %v,%v, want the table's corner 20,20", ring.Rect.X, ring.Rect.Y)
	}
	if got := itemsOf(p, l, "t", ItemBorder); len(got) != 0 {
		t.Errorf("the table paints %d borders of its own in the collapsing model", len(got))
	}
}

func TestPaintRowBackgroundSkipsTheSpacing(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><table style="position:absolute;left:0;top:0;border-spacing:10px"><tr id=r style="background:#fc0"><td style="width:40px;height:20px"></td><td style="width:40px;height:20px"></td></tr></table>`)
	// the background goes through one clip per cell
	rects := itemsOf(p, l, "r", ItemPushClipRect)
	if len(rects) != 2 {
		t.Fatalf("the row clips to %d cells, want 2", len(rects))
	}
	a, b := l.Item(rects[0]).Rect, l.Item(rects[1]).Rect
	if gap := b.X - (a.X + a.W); !near(gap, 10) {
		t.Errorf("gap between the row's rectangles is %v, want the 10 px spacing", gap)
	}
}

func TestPaintBackgroundClipText(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=d style="width:300px;font:bold 80px/90px Liberation Sans;color:transparent;background:linear-gradient(90deg,#f00,#00f);background-clip:text">HI</div>`)
	clips := itemsOf(p, l, "d", ItemPushClipPath)
	if len(clips) == 0 {
		t.Fatal("no clip path of glyph outlines")
	}
	path := l.PathOf(clips[0])
	if len(path.Verbs) < 10 {
		t.Fatalf("glyph outline has %d verbs", len(path.Verbs))
	}
	// the gradient fill is inside the clip, the plain box is not painted
	fills := itemsOf(p, l, "d", ItemFillRect)
	if len(fills) != 1 || l.Item(fills[0]).Parent != int32(clips[0]) {
		t.Fatalf("fills %v, want one inside the glyph clip", fills)
	}
}

func TestPaintBackfaceAndPerspective(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div style="position:absolute;left:0;top:0;perspective:200px">
<div id=a style="width:100px;height:50px;background:#c00;transform:rotateY(30deg)"></div>
<div id=b style="width:100px;height:50px;background:#00c;transform:rotateY(180deg);backface-visibility:hidden"></div>
<div id=c style="width:100px;height:50px;background:#0c0;transform:rotateY(180deg)"></div></div>`)
	if len(itemsOf(p, l, "a", ItemPushTransform3D)) != 1 {
		t.Error("a box turned in a perspective keeps its projection")
	}
	if n := len(itemsOf(p, l, "b", ItemFillRect)); n != 0 {
		t.Errorf("a hidden back face paints %d rectangles", n)
	}
	if n := len(itemsOf(p, l, "c", ItemFillRect)); n != 1 {
		t.Errorf("a visible back face paints %d rectangles, want 1", n)
	}
	if l.RequiredMinor() < 2 {
		t.Errorf("a projection needs minor >= 2, got %d", l.RequiredMinor())
	}
}

func TestIndividualTransformPropertiesCompose(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=a style="position:absolute;left:0;top:0;width:100px;height:100px;translate:20px 10px;rotate:90deg;scale:2;transform-origin:0 0;background:#c00"></div>`)
	ts := itemsOf(p, l, "a", ItemPushTransform)
	if len(ts) != 1 {
		t.Fatalf("%d transforms", len(ts))
	}
	// translate, then rotate, then scale apply to a point as T * R * S
	m := l.Item(ts[0]).Matrix
	want := Matrix{0, 2, -2, 0, 20, 10}
	for i := range m {
		if !near(m[i], want[i]) {
			t.Fatalf("matrix %v, want %v", m, want)
		}
	}
}

func TestPaintInlineSVGAndClipPathReference(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><svg id=s style="position:absolute;left:20px;top:20px;color:#c00" width="120" height="80" viewBox="0 0 120 80"><rect x="10" y="10" width="100" height="60" fill="currentColor"/></svg>
<svg width="0" height="0" style="position:absolute"><defs><clipPath id="c"><rect x="0" y="0" width="60" height="40"/><circle cx="90" cy="60" r="30"/></clipPath></defs></svg>
<div id=d style="position:absolute;left:200px;top:40px;width:140px;height:100px;background:#c00;clip-path:url(#c)"></div>`)
	sv := itemsOf(p, l, "s", ItemSVG)
	if len(sv) != 1 || !rectNear(l.Item(sv[0]).Rect, Rect{20, 20, 120, 80}) {
		t.Fatalf("svg items %v", sv)
	}
	if data := l.SVGOf(sv[0]); !strings.Contains(data.Markup, "<rect") || data.Color.R < 0.7 {
		t.Errorf("svg item lost its markup or colour: %+v", data)
	}
	cp := itemsOf(p, l, "d", ItemPushClipPath)
	if len(cp) != 1 {
		t.Fatalf("clip-path items %v", cp)
	}
	// the clip lies in the element's own space: the rectangle starts at its corner
	if b := l.Item(cp[0]).Local; b.X > 200.5 || b.Y > 40.5 || b.X+b.W < 200+120 {
		t.Errorf("clip bounds %v do not span the rectangle and circle", b)
	}
}

// Kerning moves a glyph without moving the pen; the offset reaches the list.
func TestGlyphOffsetsReachTheList(t *testing.T) {
	_, l := paintPage(t, `<meta charset=utf-8><body style="margin:0"><p dir=rtl style="margin:0;font:28px/34px Liberation Sans">`+"\u05d0\u05d1\u05d2 \u05d3\u05d4"+`</p>`)
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind != ItemGlyphRun {
			continue
		}
		_, x, _, cl := l.GlyphsOf(i)
		// the second glyph is placed 61 font units (0.83 px) before the pen
		if got := x[1]; !(got < 17.5 && got > 16.5) {
			t.Errorf("glyph 1 at %v, want about 16.9", got)
		}
		if cl[0] != 9 {
			t.Errorf("first glyph's cluster = %d, want the last letter at byte 9", cl[0])
		}
		return
	}
	t.Fatal("no glyph run")
}

// The clip property of CSS 2.2 section 11.1.2 cuts an absolutely positioned
// box to a rectangle measured from its border box, and does nothing otherwise.
func TestClipPropertyOnPositionedBox(t *testing.T) {
	p := newTestPage(t, `<div id=a style="position:absolute;width:100px;height:100px;background:red;clip:rect(10px, 60px, 50px, 20px)"></div>
<div id=b style="width:100px;height:100px;background:red;clip:rect(10px, 60px, 50px, 20px)"></div>`, 300, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if n := len(itemsOf(p, l, "a", ItemPushClipPath)); n != 1 {
		t.Errorf("positioned box has %d clip paths, want 1", n)
	}
	if n := len(itemsOf(p, l, "b", ItemPushClipPath)); n != 0 {
		t.Errorf("static box has %d clip paths, want 0", n)
	}
}

func TestClipPropertyMixedSeparatorsIgnored(t *testing.T) {
	p := newTestPage(t, `<div id=a style="position:absolute;width:100px;height:100px;clip:rect(50px, 150px 150px, 50px)"></div>
<div id=b style="position:absolute;width:100px;height:100px;clip:rect(50px 150px 150px 50px)"></div>`, 300, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if n := len(itemsOf(p, l, "a", ItemPushClipPath)); n != 0 {
		t.Errorf("mixed separators gave %d clip paths, want 0", n)
	}
	if n := len(itemsOf(p, l, "b", ItemPushClipPath)); n != 1 {
		t.Errorf("white space separators gave %d clip paths, want 1", n)
	}
}
