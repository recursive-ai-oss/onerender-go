package onerender

import (
	"math"
	"testing"
)

func TestClientRectsOfCulledInlineAreItems(t *testing.T) {
	// An inline box with no decoration reports one rectangle per item inside
	// it: a text piece per line, a zero-width piece per <wbr> and <br>, a
	// hyphen of its own. The wbr element itself reports none, yet keeps its
	// bounding box. A decorated inline box keeps one rectangle per line.
	p := newTestPage(t, `<body style="margin:0;font:16px/20px 'Liberation Sans'">
<div style="width:80px"><span id=w>wbr<wbr id=wb>test<wbr>case</span></div>
<div style="width:80px"><span id=b>br<br>lines</span></div>
<div style="width:80px"><span id=h>super&shy;cali&shy;fragilistic</span></div>
<div style="width:300px"><b id=n>one <i>two</i> three</b> <b id=d style="padding:0 2px">one <i>two</i> three</b></div>`, 400, 300)
	count := func(id string) int { return len(p.Rects(byID(t, p, id))) }
	if got := count("w"); got != 5 {
		t.Errorf("wbr span: %d rects, want 5 (got %v)", got, p.Rects(byID(t, p, "w")))
	}
	if got := count("wb"); got != 0 {
		t.Errorf("wbr element: %d rects, want 0", got)
	}
	if _, ok := p.BoundingClientRect(byID(t, p, "wb")); !ok {
		t.Errorf("wbr element has no bounding box")
	}
	if got := count("b"); got != 3 {
		t.Errorf("br span: %d rects, want 3", got)
	}
	if got := count("h"); got != 3 {
		t.Errorf("hyphen span: %d rects, want text, hyphen, text", got)
	}
	if got := count("n"); got != 3 {
		t.Errorf("culled b: %d rects, want one per text item", got)
	}
	if got := count("d"); got != 1 {
		t.Errorf("padded b: %d rects, want 1", got)
	}
}

func TestHitClipPathAndCaretBetweenBlocks(t *testing.T) {
	// A point outside a box's clip-path hits what is behind it, and a caret
	// position over the gap between two paragraphs, or beside one, falls in
	// the paragraph the point's height reaches.
	p := newTestPage(t, `<body style="margin:0;font:16px/20px 'Liberation Sans'">
<div id=a style="position:absolute;left:0;top:0;width:100px;height:100px;background:#9c9"></div>
<div id=b style="position:absolute;left:0;top:0;width:100px;height:100px;clip-path:circle(30px at 50% 50%);background:#c99"></div>
<div style="position:absolute;top:200px;width:300px"><p id=p1 style="margin:0;width:120px">first paragraph</p><p id=p2 style="margin:10px 0 0;width:120px">second</p></div>`, 400, 400)
	if got := p.ElementFromPoint(50, 50); got != byID(t, p, "b") {
		t.Errorf("centre of the circle hits %v, want b", got)
	}
	if got := p.ElementFromPoint(5, 5); got != byID(t, p, "a") {
		t.Errorf("corner outside the circle hits %v, want a", got)
	}
	c, ok := p.CaretFromPoint(250, 205)
	if !ok || !c.InText || c.Element != byID(t, p, "p1") || c.Offset != len("first paragraph") {
		t.Errorf("caret beside the first line: %+v, want the end of p1", c)
	}
	c, _ = p.CaretFromPoint(60, 227)
	if !c.InText || c.Element != byID(t, p, "p2") || c.Offset != 0 {
		t.Errorf("caret in the gap: %+v, want the start of p2", c)
	}
}

func TestLineBesideFloatTakenWholeHeight(t *testing.T) {
	// A line that is taller than its strut because of an inline-block meets a
	// float below its first estimate: the whole line shifts beside the float.
	p := newTestPage(t, `<body style="margin:0;font:16px/20px 'Liberation Sans'"><div style="width:300px">
<div style="float:left;width:0;height:25px"></div><div style="float:left;clear:left;width:50px;height:20px"></div><span id=s style="display:inline-block;width:20px;height:60px;vertical-align:top"></span></div>`, 400, 300)
	if r := rectOf(t, p, "s"); !near(r.X, 50) {
		t.Errorf("inline-block at x=%v, want 50 beside the float", r.X)
	}
}

func TestLayoutContainmentBaselineAndMinHeightKeywords(t *testing.T) {
	// An inline-block with layout containment sits on its bottom margin edge;
	// min-height: max-content is the content height, which a smaller height
	// does not undercut.
	p := newTestPage(t, `<body style="margin:0;font:16px/20px 'Liberation Sans'"><div style="width:300px">
<span id=a style="display:inline-block;contain:layout;width:30px;height:30px"><div style="height:10px"></div>base</span><span id=b style="display:inline-block">x</span></div>
<div id=m style="min-height:max-content;height:5px"><div style="height:30px"></div></div>`, 400, 300)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); math.Abs(a.Y+a.H-(b.Y+15)) > 1 {
		t.Errorf("contained box bottom %v is not the baseline (b at %v..%v)", a.Y+a.H, b.Y, b.Y+b.H)
	}
	if m := rectOf(t, p, "m"); !near(m.H, 30) {
		t.Errorf("min-height: max-content gives %v, want 30", m.H)
	}
}

func TestRubyAnnotationSitsAboveBase(t *testing.T) {
	// The annotation is half the base's size, as wide as the base, above it,
	// and adds nothing to the line (CSS Ruby 1 section 3).
	p := newTestPage(t, `<!DOCTYPE html>`+`<body style="margin:0;font:16px 'Liberation Sans'"><p id=p style="margin:20px 0 0"><ruby id=r>base<rt id=t>rt</rt></ruby></p>`, 400, 300)
	r, tt, pp := rectOf(t, p, "r"), rectOf(t, p, "t"), rectOf(t, p, "p")
	if !near(pp.H, 18) {
		t.Errorf("paragraph %v tall, want one 18px line", pp.H)
	}
	if !near(tt.H, 9) || !near(tt.W, r.W) || tt.Y > r.Y-7 {
		t.Errorf("annotation %v over base %v, want 9 tall, as wide, above", tt, r)
	}
}

func TestMarqueeFillsLineAndWbrDoesNotKeepSpaces(t *testing.T) {
	p := newTestPage(t, `<body style="margin:8px;font:16px 'Liberation Sans'"><p style="margin:0">ab <wbr id=w> <br></p><marquee id=m></marquee>`, 400, 300)
	if m := rectOf(t, p, "m"); !near(m.W, 384) {
		t.Errorf("marquee is %v wide, want the line's 384", m.W)
	}
	// "ab" then the space before the wbr are trimmed at the line end.
	bb, _ := p.BoundingClientRect(byID(t, p, "w"))
	if !near(bb.X, 8+17.79) && bb.X > 8+18 {
		t.Errorf("wbr at x=%v, want it right after the text", bb.X)
	}
}

func TestEllipsisTextRectsReportKeptText(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px 'Liberation Sans'"><div id=d style="width:100px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis">A single line that is too long</div>`, 400, 300)
	rs := p.TextRects(p.Tree().FirstChild(byID(t, p, "d")))
	if len(rs) != 2 || !(rs[1].W < 100 && rs[1].W > 70) || rs[1].X != rs[0].X {
		t.Errorf("text rects %v, want the whole text then the kept part", rs)
	}
}

func TestInlineListItemIsAnInlineBoxWithMarker(t *testing.T) {
	// display: list-item inline makes an inline box, not an atomic one: it is
	// one text line tall, and its marker sits inside it (CSS Display 3 section
	// 2.7).
	p := newTestPage(t, `<body style="margin:0;font:16px/20px 'Liberation Sans'"><div style="width:300px"><span id=s style="display:list-item inline">lii</span> after</div>`, 400, 300)
	r := rectOf(t, p, "s")
	if !near(r.H, 17) || r.W < 30 {
		t.Errorf("inline list item is %v, want 17 tall and wider than its text by the marker", r)
	}
}

func TestDarkSchemeControlColours(t *testing.T) {
	p := newTestPage(t, `<html style="color-scheme:dark"><body><button id=b>b</button><select id=s><option>s</select><input id=r type=range>`, 400, 300)
	for _, c := range []struct{ id, prop, want string }{
		{"b", "border-top-color", "rgb(255, 255, 255)"},
		{"s", "background-color", "rgb(107, 107, 107)"},
		{"r", "color", "rgb(157, 150, 142)"},
		{"r", "background-color", "rgb(59, 59, 59)"},
	} {
		if got, _ := p.ResolvedValue(byID(t, p, c.id), "", c.prop); got != c.want {
			t.Errorf("%s %s = %q, want %q", c.id, c.prop, got, c.want)
		}
	}
}

func TestRubyColumnsPairBasesWithAnnotations(t *testing.T) {
	// CSS Ruby 1 section 2: each run of base text pairs with the annotation
	// after it, and the pairs sit side by side; the container is as tall as
	// one base and the annotations sit over (or, with ruby-position: under,
	// below) it.
	for _, tc := range []struct {
		pos  string
		over bool
	}{{"", true}, {"ruby-position:under", false}} {
		p := newTestPage(t, `<body style="margin:0;font:20px/1 Liberation Sans"><p style="margin:30px 0"><ruby id=r style="`+tc.pos+`">ab<rt id=t1>x</rt>cd<rt id=t2>y</rt></ruby></p>`, 400, 300)
		r, t1, t2 := rectOf(t, p, "r"), rectOf(t, p, "t1"), rectOf(t, p, "t2")
		if r.H > 24 {
			t.Errorf("%s: ruby is %v tall, want one base line", tc.pos, r.H)
		}
		if !(t2.X > t1.X+t1.W-0.01) {
			t.Errorf("%s: annotations at %v and %v, want them side by side", tc.pos, t1, t2)
		}
		if tc.over && t1.Y >= r.Y || !tc.over && t1.Y < r.Y+r.H-2 {
			t.Errorf("%s: annotation %v against ruby %v", tc.pos, t1, r)
		}
	}
}

func TestRubyGrowsLineUnlessMarginAbsorbsIt(t *testing.T) {
	// The annotation over the first line takes the margin before the block
	// first and makes the line taller by what is left.
	h := func(margin string) float64 {
		p := newTestPage(t, `<body style="margin:0;font:20px/1 Liberation Sans"><p id=p style="margin:`+margin+` 0 0"><ruby>ab<rt>x</rt></ruby></p>`, 400, 300)
		return rectOf(t, p, "p").H
	}
	if a, b := h("0"), h("40px"); !(a > b+3) {
		t.Errorf("heights %v without margin, %v with it: want the margin to absorb the growth", a, b)
	}
}
