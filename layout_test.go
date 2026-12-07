package onerender

import (
	"errors"
	"strings"
	"testing"
)

// Block layout, margin collapsing, floats, positioning and inline layout.
// Documents set body{margin:0} so offsets are the ones the test names.

const zero = `<style>html,body{margin:0}</style>`

func TestBlockWidthsAndHeights(t *testing.T) {
	// CSS 2.2 section 10.3.3: auto width fills the containing block; auto
	// margins centre a block of fixed width; section 10.6.3: auto height is
	// the content height.
	p := newTestPage(t, zero+`
<div id=a style="height:30px"></div>
<div id=b style="width:200px;height:10px;margin:0 auto"></div>
<div id=c style="width:50%;height:10px;margin-left:20px"></div>
<div id=d style="padding:5px;border:2px solid;height:10px"></div>
<div id=e style="box-sizing:border-box;width:100px;padding:10px;border:5px solid;height:40px"></div>`, 400, 300)
	wantRect(t, p, "a", 0, 0, 400, 30)
	wantRect(t, p, "b", 100, 30, 200, 10)
	wantRect(t, p, "c", 20, 40, 200, 10)
	wantRect(t, p, "d", 0, 50, 400, 24)
	// CSS Box Sizing 3 section 4: border-box width includes padding and border.
	wantRect(t, p, "e", 0, 74, 100, 40)
}

func TestMinMaxSizes(t *testing.T) {
	// CSS 2.2 section 10.4: min-width wins over max-width; both clamp width.
	p := newTestPage(t, zero+`
<div id=a style="width:500px;max-width:120px;height:5px"></div>
<div id=b style="width:10px;min-width:60px;height:5px"></div>
<div id=c style="width:10px;min-width:60px;max-width:30px;height:5px"></div>
<div id=d style="height:5px;min-height:20px"></div>`, 400, 300)
	wantRect(t, p, "a", 0, 0, 120, 5)
	wantRect(t, p, "b", 0, 5, 60, 5)
	wantRect(t, p, "c", 0, 10, 60, 5)
	wantRect(t, p, "d", 0, 15, 400, 20)
}

func TestMarginCollapsing(t *testing.T) {
	// CSS 2.2 section 8.3.1.
	cases := []struct {
		name, html string
		id         string
		y, h       float64
	}{
		{"siblings take the larger margin", `<div style="height:10px;margin-bottom:20px"></div><div id=t style="height:10px;margin-top:30px"></div>`, "t", 40, 10},
		{"positive and negative add", `<div style="height:10px;margin-bottom:20px"></div><div id=t style="height:10px;margin-top:-8px"></div>`, "t", 22, 10},
		{"two negatives take the most negative", `<div style="height:10px;margin-bottom:-5px"></div><div id=t style="height:10px;margin-top:-9px"></div>`, "t", 1, 10},
		{"first child margin leaves through the parent", `<div id=t style="height:30px"><div style="margin-top:20px;height:10px"></div></div>`, "t", 20, 30},
		{"padding stops collapsing", `<div id=t style="padding-top:1px"><div style="margin-top:20px;height:10px"></div></div>`, "t", 0, 31},
		{"border stops collapsing", `<div id=t style="border-top:1px solid"><div style="margin-top:20px;height:10px"></div></div>`, "t", 0, 31},
		{"overflow stops collapsing", `<div id=t style="overflow:hidden"><div style="margin-top:20px;height:10px"></div></div>`, "t", 0, 30},
		{"last child margin leaves through the parent", `<div id=t><div style="height:10px;margin-bottom:20px"></div></div><div id=u style="height:5px"></div>`, "t", 0, 10},
		{"an empty block collapses through", `<div style="height:10px"></div><div style="margin:15px 0"></div><div id=t style="height:10px"></div>`, "t", 25, 10},
	}
	for _, c := range cases {
		p := newTestPage(t, zero+c.html, 400, 300)
		r := rectOf(t, p, c.id)
		if !near(r.Y, c.y) || !near(r.H, c.h) {
			t.Errorf("%s: #%s y=%v h=%v, want y=%v h=%v", c.name, c.id, r.Y, r.H, c.y, c.h)
		}
	}
	// The collapsed margin below the first child lands after its parent.
	p := newTestPage(t, zero+`<div id=t><div style="height:10px;margin-bottom:20px"></div></div><div id=u style="height:5px"></div>`, 400, 300)
	wantRect(t, p, "u", 0, 30, 400, 5)
}

func TestClearanceAndFloats(t *testing.T) {
	// CSS 2.2 section 9.5: a left float sits at the left edge, a following
	// float stacks beside it while it fits, and wraps below when it does not.
	p := newTestPage(t, zero+`
<div id=a style="float:left;width:100px;height:40px"></div>
<div id=b style="float:left;width:100px;height:30px"></div>
<div id=c style="float:right;width:150px;height:20px"></div>
<div id=d style="float:left;width:200px;height:10px"></div>`, 400, 300)
	wantRect(t, p, "a", 0, 0, 100, 40)
	wantRect(t, p, "b", 100, 0, 100, 30)
	wantRect(t, p, "c", 250, 0, 150, 20)
	// 100+100+150 leaves 50px at the top; the 200px float moves down until
	// it fits, which is below the right float, next to the left ones
	// (section 9.5.1 rules 7 and 8).
	wantRect(t, p, "d", 200, 20, 200, 10)
}

func TestFloatsNarrowLinesAndClear(t *testing.T) {
	p := newTestPage(t, zero+`
<div id=f style="float:left;width:100px;height:50px"></div>
<div id=text style="width:300px">aaa bbb ccc ddd eee fff</div>
<div id=clr style="clear:left;height:5px"></div>`, 400, 300)
	// CSS 2.2 section 9.4.2: line boxes next to a float are shortened.
	rs := p.TextRects(firstChild(p, byID(t, p, "text")))
	if len(rs) == 0 {
		t.Fatal("no text fragments")
	}
	if rs[0].X < 100-0.01 {
		t.Errorf("first line starts at x=%v, want at or right of the float edge 100", rs[0].X)
	}
	// Section 9.5.2: clear moves the box below the float.
	wantRect(t, p, "clr", 0, 50, 400, 5)
}

func TestFloatsDoNotChangeBlockHeightExceptInBFC(t *testing.T) {
	// CSS 2.2 section 10.6.7: the auto height of a block that establishes a
	// block formatting context includes its floats; other blocks ignore them.
	p := newTestPage(t, zero+`
<div id=plain><div style="float:left;width:10px;height:40px"></div></div>
<div style="clear:both;height:1px"></div>
<div id=root style="overflow:hidden"><div style="float:left;width:10px;height:40px"></div></div>
<div id=flow style="display:flow-root"><div style="float:left;width:10px;height:25px"></div></div>`, 400, 300)
	wantRect(t, p, "plain", 0, 0, 400, 0)
	wantRect(t, p, "root", 0, 41, 400, 40)
	wantRect(t, p, "flow", 0, 81, 400, 25)
}

func TestPositioning(t *testing.T) {
	p := newTestPage(t, zero+`
<div id=rel style="position:relative;left:10px;top:5px;width:50px;height:20px"></div>
<div id=after style="height:7px"></div>
<div id=cb style="position:relative;margin-left:30px;margin-top:20px;width:200px;height:100px">
 <div id=tl style="position:absolute;left:5px;top:6px;width:10px;height:10px"></div>
 <div id=br style="position:absolute;right:5px;bottom:4px;width:10px;height:10px"></div>
 <div id=stretch style="position:absolute;left:10px;right:20px;top:0;height:5px"></div>
 <div id=pct style="position:absolute;left:50%;top:50%;width:10%;height:10%"></div>
</div>
<div id=fx style="position:fixed;right:0;bottom:0;width:40px;height:30px"></div>`, 400, 300)
	// CSS 2.2 section 9.4.3: relative positioning shifts the box but not its siblings.
	wantRect(t, p, "rel", 10, 5, 50, 20)
	wantRect(t, p, "after", 0, 20, 400, 7)
	// Section 10.3.7 and 10.6.4: offsets are from the padding edge of the
	// containing block, and over-constrained widths resolve from the free space.
	wantRect(t, p, "tl", 35, 53, 10, 10)
	wantRect(t, p, "br", 30+200-5-10, 47+100-4-10, 10, 10)
	wantRect(t, p, "stretch", 40, 47, 170, 5)
	wantRect(t, p, "pct", 30+100, 47+50, 20, 10)
	// Section 9.6.1: fixed boxes use the viewport.
	wantRect(t, p, "fx", 360, 270, 40, 30)
}

func TestAbsoluteShrinkToFit(t *testing.T) {
	// CSS 2.2 section 10.3.7: auto width of an absolute box is shrink-to-fit.
	p := newTestPage(t, zero+`<div style="position:relative;width:300px;height:50px"><div id=a style="position:absolute;left:0;top:0">short</div><div id=b style="position:absolute;left:0;top:20px;max-width:60px">many words that need to wrap here</div></div>`, 400, 300)
	r := rectOf(t, p, "a")
	if r.W <= 0 || r.W > 100 {
		t.Errorf("shrink-to-fit width = %v, want the width of the word", r.W)
	}
	if b := rectOf(t, p, "b"); b.W > 60.01 || b.H < 2*r.H*0.9 {
		t.Errorf("wrapped box = %v, want width at most 60 and several lines", b)
	}
}

func TestDisplayNoneHasNoBox(t *testing.T) {
	// CSS Display 3 section 2.7: display:none generates no box.
	p := newTestPage(t, zero+`<div id=a style="display:none;height:50px"></div><div id=b style="height:10px"></div>`, 400, 300)
	if _, ok := p.BoundingClientRect(byID(t, p, "a")); ok {
		t.Error("display:none element has a box")
	}
	wantRect(t, p, "b", 0, 0, 400, 10)
}

func TestInlineWrapping(t *testing.T) {
	// CSS Text 3 section 5: lines break at soft wrap opportunities, and
	// white-space:nowrap keeps one line.
	src := zero + `<div id=w style="width:100px;font:16px/20px 'Liberation Sans'">alpha beta gamma delta epsilon</div>` +
		`<div id=n style="width:100px;font:16px/20px 'Liberation Sans';white-space:nowrap">alpha beta gamma delta epsilon</div>`
	p := newTestPage(t, src, 400, 300)
	w := rectOf(t, p, "w")
	if w.H < 40 || !near(float64(int(w.H))/20, w.H/20) {
		t.Errorf("wrapped height = %v, want a whole number of 20px lines, at least two", w.H)
	}
	for _, r := range p.TextRects(firstChild(p, byID(t, p, "w"))) {
		if r.X+r.W > 100.01 {
			t.Errorf("line piece %v overflows the 100px box", r)
		}
	}
	n := rectOf(t, p, "n")
	if !near(n.H, 20) {
		t.Errorf("nowrap height = %v, want one 20px line", n.H)
	}
	if rs := p.TextRects(firstChild(p, byID(t, p, "n"))); len(rs) != 1 || rs[0].W <= 100 {
		t.Errorf("nowrap text rects = %v, want one piece wider than the box", rs)
	}
}

func TestLineHeightAndAlignment(t *testing.T) {
	// CSS 2.2 section 10.8.1: a line box is at least line-height tall, and
	// CSS Text 3 section 7.1 aligns the content inside it.
	p := newTestPage(t, zero+`
<div id=a style="line-height:30px">x</div>
<div id=c style="text-align:center;width:200px;font-size:16px">mid</div>
<div id=r style="text-align:right;width:200px;font-size:16px">end</div>`, 400, 300)
	wantRect(t, p, "a", 0, 0, 400, 30)
	c := p.TextRects(firstChild(p, byID(t, p, "c")))[0]
	r := p.TextRects(firstChild(p, byID(t, p, "r")))[0]
	if !near(c.X+c.W/2, 100) {
		t.Errorf("centred text spans %v, want its middle at 100", c)
	}
	if !near(r.X+r.W, 200) {
		t.Errorf("right-aligned text spans %v, want its right edge at 200", r)
	}
}

func TestInlineBoxSplitsAcrossLines(t *testing.T) {
	// CSS 2.2 section 9.4.2: an inline box that wraps has a fragment per line.
	p := newTestPage(t, zero+`<div style="width:60px;font:16px/20px 'Liberation Sans'"><span id=s>one two three four</span></div>`, 400, 300)
	if rs := p.Rects(byID(t, p, "s")); len(rs) < 2 {
		t.Fatalf("span has %d fragments, want one per line", len(rs))
	} else if rs[0].Y >= rs[1].Y {
		t.Errorf("fragments %v are not in line order", rs)
	}
}

func TestInlineBlockSitsOnTheBaseline(t *testing.T) {
	// CSS 2.2 section 10.8.1: an inline-block with in-flow lines aligns its
	// last line's baseline with the parent's; with vertical-align:top it
	// aligns its top with the line box.
	p := newTestPage(t, zero+`<div style="font:16px/20px 'Liberation Sans'">x<span id=a style="display:inline-block;width:20px;height:40px;vertical-align:top"></span></div>`, 400, 300)
	a := rectOf(t, p, "a")
	if !near(a.Y, 0) || !near(a.H, 40) {
		t.Errorf("top-aligned inline-block = %v, want y=0 height 40", a)
	}
}

func TestWhiteSpacePre(t *testing.T) {
	// CSS Text 3 section 3: pre keeps newlines and spaces.
	p := newTestPage(t, zero+"<div id=a style=\"white-space:pre;line-height:20px\">a\n\nb</div>", 400, 300)
	wantRect(t, p, "a", 0, 0, 400, 60)
	p = newTestPage(t, zero+"<div id=a style=\"line-height:20px\">a\n\nb</div>", 400, 300)
	wantRect(t, p, "a", 0, 0, 400, 20)
}

func TestHitTesting(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html>`+zero+`
<div id=back style="position:absolute;left:0;top:0;width:100px;height:100px;z-index:1"></div>
<div id=front style="position:absolute;left:50px;top:50px;width:100px;height:100px;z-index:2"></div>
<div id=ghost style="position:absolute;left:200px;top:0;width:50px;height:50px;z-index:5;pointer-events:none"></div>
<div id=under style="position:absolute;left:200px;top:0;width:50px;height:50px;z-index:1"></div>
<div id=hid style="position:absolute;left:300px;top:0;width:50px;height:50px;visibility:hidden"></div>
<div id=fl style="float:left;margin-top:200px;width:30px;height:30px"></div>`, 400, 300)
	at := func(x, y float64) string {
		id := p.ElementFromPoint(x, y)
		if id == NoNode {
			return ""
		}
		v, _ := p.Tree().Attr(id, "id")
		if v == "" {
			return p.Tag(id)
		}
		return v
	}
	// CSS 2.2 Appendix E: higher z-index paints, and so hits, on top.
	for _, c := range []struct {
		x, y float64
		want string
	}{
		{10, 10, "back"}, {75, 75, "front"}, {120, 120, "front"}, {225, 25, "under"}, // pointer-events:none passes through
		{325, 25, "html"},  // visibility:hidden is not hit
		{10, 215, "fl"},    // a float over the root
		{399, 299, "html"}, // nothing there but the root
	} {
		if got := at(c.x, c.y); got != c.want {
			t.Errorf("hit (%v,%v) = %q, want %q", c.x, c.y, got, c.want)
		}
	}
	// CSS Values: points outside the viewport hit nothing.
	if id := p.ElementFromPoint(-1, 5); id != NoNode {
		t.Errorf("point left of the viewport hit %d", id)
	}
	if id := p.ElementFromPoint(400, 5); id != NoNode {
		t.Errorf("point at the right edge hit %d", id)
	}
	// ElementsFromPoint lists topmost first and ends at the root element.
	ids := p.ElementsFromPoint(75, 75)
	if len(ids) < 3 || ids[0] != byID(t, p, "front") || ids[1] != byID(t, p, "back") || ids[len(ids)-1] != p.Tree().Root() {
		t.Errorf("ElementsFromPoint(75,75) = %v", ids)
	}
}

func TestHitTestingTransformAndClip(t *testing.T) {
	// CSS Transforms 1 section 6: hit testing follows the transformed box.
	p := newTestPage(t, zero+`
<div id=moved style="width:50px;height:50px;transform:translate(100px,100px)"></div>
<div id=clip style="position:absolute;left:0;top:200px;width:40px;height:40px;overflow:hidden"><div id=inner style="width:100px;height:100px"></div></div>`, 400, 300)
	name := func(x, y float64) string {
		v, _ := p.Tree().Attr(p.ElementFromPoint(x, y), "id")
		return v
	}
	if got := name(120, 120); got != "moved" {
		t.Errorf("translated box not hit at its new place: %q", got)
	}
	if got := name(20, 20); got == "moved" {
		t.Errorf("translated box still hit at its old place")
	}
	// CSS Overflow 3 section 3: overflow clips hit testing too.
	if got := name(20, 220); got != "inner" {
		t.Errorf("inside the clip: %q", got)
	}
	if got := name(60, 220); got == "inner" {
		t.Errorf("outside the clip still hits the clipped child")
	}
}

func TestScrollOffsetMovesHits(t *testing.T) {
	p := newTestPage(t, zero+`<div id=a style="height:500px"></div><div id=b style="height:500px"></div>`, 400, 300)
	if id := p.ElementFromPoint(10, 10); id != byID(t, p, "a") {
		t.Fatalf("unscrolled hit %d", id)
	}
	p.SetScroll(0, 600)
	if id := p.ElementFromPoint(10, 10); id != byID(t, p, "b") {
		t.Errorf("scrolled hit %d, want #b", id)
	}
}

func TestPageBuilderAPI(t *testing.T) {
	// The second front end: a tree built with Go calls, no HTML.
	p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
	tr := p.Tree()
	rootStyle := NewStyle()
	rootStyle.Display = DisplayBlock
	root := tr.NewElement("div", rootStyle)
	tr.SetRoot(root)
	mk := func(h float64) NodeID {
		s := NewStyle()
		s.Display = DisplayBlock
		s.Height = PxLength(h)
		s.Margin[0] = PxLength(10)
		id := tr.NewElement("div", s)
		tr.AppendChild(root, id)
		return id
	}
	a, b := mk(20), mk(30)
	p.Layout()
	if r, _ := p.BoundingClientRect(a); !near(r.Y, 10) || !near(r.W, 300) || !near(r.H, 20) {
		t.Errorf("first child = %v", r)
	}
	if r, _ := p.BoundingClientRect(b); !near(r.Y, 40) {
		t.Errorf("second child y = %v, want 40 (margins collapse between siblings)", r.Y)
	}
	// An edit relays out only what it touches, and the result is the same as
	// building the final tree.
	st := *tr.Style(a)
	st.Height = PxLength(60)
	tr.SetStyle(a, &st)
	p.Layout()
	if r, _ := p.BoundingClientRect(b); !near(r.Y, 80) {
		t.Errorf("second child y after resize = %v, want 80", r.Y)
	}
	tr.Remove(a)
	p.Layout()
	if _, ok := p.BoundingClientRect(a); ok {
		t.Error("removed node still has a box")
	}
	if r, _ := p.BoundingClientRect(b); !near(r.Y, 10) {
		t.Errorf("second child y after removal = %v, want 10", r.Y)
	}
	tr.SetAttr(b, "id", "x")
	if v, ok := tr.Attr(b, "id"); !ok || v != "x" {
		t.Errorf("Attr = %q, %v", v, ok)
	}
}

func TestTreeStructure(t *testing.T) {
	tr := newTree(Limits{}, nil)
	s := NewStyle()
	p := tr.NewElement("div", s)
	c1, c2, c3 := tr.NewText("a"), tr.NewElement("span", s), tr.NewText("c")
	tr.AppendChild(p, c1)
	tr.AppendChild(p, c3)
	tr.InsertBefore(p, c2, c3)
	var got []NodeID
	for c := tr.FirstChild(p); c != NoNode; c = tr.NextSibling(c) {
		got = append(got, c)
	}
	if len(got) != 3 || got[0] != c1 || got[1] != c2 || got[2] != c3 {
		t.Fatalf("children = %v, want %v", got, []NodeID{c1, c2, c3})
	}
	if tr.PrevSibling(c3) != c2 || tr.LastChild(p) != c3 || tr.Parent(c2) != p {
		t.Error("sibling or parent links are wrong")
	}
	// A node cannot become its own ancestor.
	tr.AppendChild(c2, p)
	if tr.Parent(p) != NoNode {
		t.Error("cycle was created")
	}
	// Moving a node detaches it first.
	tr.AppendChild(p, c1)
	if tr.FirstChild(p) != c2 || tr.LastChild(p) != c1 {
		t.Error("move did not detach")
	}
	tr.SetText(c1, "z")
	if tr.Text(c1) != "z" || tr.Kind(c1) != NodeText || tr.Kind(p) != NodeElement || tr.Kind(NoNode) != NodeInvalid {
		t.Error("kinds or text wrong")
	}
	// Invalid ids are ignored, not panics.
	tr.AppendChild(NoNode, c1)
	tr.SetText(p, "x")
	tr.Remove(NodeID(9999))
	if tr.Tag(NodeID(9999)) != "" {
		t.Error("tag of a missing node")
	}
}

func TestSetStyleSameValueMarksNothing(t *testing.T) {
	p := NewPage(Options{Fonts: loadTestFonts(t)})
	tr := p.Tree()
	s := NewStyle()
	s.Display = DisplayBlock
	root := tr.NewElement("div", s)
	tr.SetRoot(root)
	p.Layout()
	before := p.Root()
	same := *s
	tr.SetStyle(root, &same)
	p.Layout()
	if p.Root() != before {
		t.Error("an unchanged style relaid out the page")
	}
}

func TestPageErrorsAndLimits(t *testing.T) {
	p := NewPage(Options{})
	if err := p.LoadDocument(nil); !errors.Is(err, ErrNoRoot) {
		t.Errorf("LoadDocument(nil) = %v, want ErrNoRoot", err)
	}
	p.Layout() // an empty page lays out to nothing
	if p.Root() != nil {
		t.Error("empty page has a root fragment")
	}
	if w, h := p.Viewport(); w != 1280 || h != 720 {
		t.Errorf("default viewport = %v x %v", w, h)
	}
	p.SetViewport(-5, 10) // ignored
	if w, h := p.Viewport(); w != 1280 || h != 720 {
		t.Errorf("invalid viewport accepted: %v x %v", w, h)
	}

	// Nesting past MaxDepth is laid out as empty, without recursing on it.
	var sb strings.Builder
	for i := 0; i < 3000; i++ {
		sb.WriteString("<div>")
	}
	sb.WriteString("x")
	q := NewPage(Options{Fonts: loadTestFonts(t), Limits: Limits{MaxBoxDepth: 50}})
	if err := q.LoadDocument(parseHTML(t, sb.String())); err != nil {
		t.Fatal(err)
	}
	q.Layout()
	if q.Root() == nil {
		t.Error("a deep document has no layout")
	}
}

func TestDepthLimitDiagnostic(t *testing.T) {
	q := NewPage(Options{Fonts: loadTestFonts(t), Limits: Limits{MaxBoxDepth: 50}})
	if err := q.LoadDocument(parseHTML(t, strings.Repeat("<div>", 200)+"x")); err != nil {
		t.Fatal(err)
	}
	q.Layout()
	if len(q.Diagnostics()) == 0 {
		t.Error("no diagnostic for a document deeper than MaxDepth")
	}
}

func TestLimitsBoundWork(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 500; i++ {
		sb.WriteString("<p>word</p>")
	}
	p := NewPage(Options{Fonts: loadTestFonts(t), Limits: Limits{MaxBoxes: 40}})
	if err := p.LoadDocument(parseHTML(t, sb.String())); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	n := 0
	for id := NodeID(1); int(id) < p.Tree().Len(); id++ {
		if p.Tree().Kind(id) == NodeElement {
			if _, ok := p.BoundingClientRect(id); ok {
				n++
			}
		}
	}
	if n > 60 {
		t.Errorf("%d elements have boxes with MaxBoxes 40", n)
	}
	if len(p.Diagnostics()) == 0 {
		t.Error("no diagnostic when MaxBoxes dropped children")
	}
}

func TestDOMNodeMapping(t *testing.T) {
	p := newTestPage(t, `<body><div id=a>t</div></body>`, 100, 100)
	a := byID(t, p, "a")
	n := p.DOMNode(a)
	if !n.Valid() || !n.Is("div") {
		t.Fatalf("DOMNode = %v", n)
	}
	if p.NodeOf(n) != a {
		t.Error("NodeOf does not invert DOMNode")
	}
	if p.DOMNode(NoNode).Valid() || p.DOMNode(NodeID(9999)).Valid() {
		t.Error("DOMNode of a bad id is valid")
	}
}

// firstChild returns the first child of an element.
func firstChild(p *Page, id NodeID) NodeID { return p.Tree().FirstChild(id) }

func TestTextNodeAsRootLaysOutNothing(t *testing.T) {
	// A text node cannot be the root element; setting one used to dereference
	// its missing style.
	p := NewPage(Options{Fonts: loadTestFonts(t)})
	p.Tree().SetRoot(p.Tree().NewText("x"))
	p.Layout()
	if p.Root() != nil {
		t.Error("a text root produced a fragment")
	}
}

func TestInsertBeforeItself(t *testing.T) {
	// DOM Standard section 4.2.3: inserting a node before itself leaves it in
	// place. It used to link the node to itself, and freeing it ran forever.
	tr := newTree(Limits{}, nil)
	s := NewStyle()
	p, a, b := tr.NewElement("div", s), tr.NewElement("div", s), tr.NewElement("div", s)
	tr.AppendChild(p, a)
	tr.AppendChild(p, b)
	tr.InsertBefore(p, a, a)
	tr.InsertBefore(p, b, b)
	if tr.FirstChild(p) != a || tr.LastChild(p) != b || tr.NextSibling(a) != b || tr.PrevSibling(b) != a {
		t.Fatalf("children changed: first %d last %d", tr.FirstChild(p), tr.LastChild(p))
	}
	tr.Remove(p)
	tr.Free(p)
}

// A calc() min-height that mixes a length and a percentage keeps its length
// part when the containing block's height depends on its content (CSS 2.2
// section 10.7).
func TestMinHeightCalcPercentOfAutoHeight(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html>`+`<body style="margin:0"><div><div><div id=a style="min-height:calc(25px + 50%)"><div style="height:10px"></div></div></div></div>
<div><div id=b style="min-height:calc(50% - 30px)"><div style="height:10px"></div></div></div></body>`, 400, 300)
	if h := p.Rects(byID(t, p, "a"))[0].H; h != 25 {
		t.Errorf("a is %v tall, want 25", h)
	}
	if h := p.Rects(byID(t, p, "b"))[0].H; h != 10 {
		t.Errorf("b is %v tall, want 10", h)
	}
}

// Paint containment keeps an element's overflow on the element: the body's
// overflow does not move to the viewport (CSS Overflow 3 section 3.3).
func TestPaintContainmentStopsOverflowPropagation(t *testing.T) {
	for contain, want := range map[string]bool{"none": true, "paint": false} {
		p := newTestPage(t, `<body style="overflow:clip;contain:`+contain+`;width:30px;height:30px"><div style="height:5000px"></div></body>`, 200, 200)
		p.Layout()
		var body *Box
		for _, ch := range p.rootBox.Children {
			if ch.Node != NoNode && p.tree.Tag(ch.Node) == "body" {
				body = ch
			}
		}
		if body == nil || body.ovProp != want {
			t.Errorf("contain:%s: body propagates its overflow = %v, want %v", contain, body != nil && body.ovProp, want)
		}
	}
}

// A wrapped inline box has an end edge only on its last line: every earlier
// piece is marked as continued, so no border or rounded corner closes it
// (CSS Backgrounds 3 section 7.1, box-decoration-break: slice).
func TestWrappedInlineBoxPiecesAreContinued(t *testing.T) {
	p := newTestPage(t, `<div style="width:100px;font:20px Liberation Sans"><span id=a style="border:5px solid">aaaa bbbb cccc dddd eeee</span></div>`, 400, 300)
	p.Layout()
	id := byID(t, p, "a")
	var cont []bool
	var walk func(f *Fragment)
	walk = func(f *Fragment) {
		if f.Kind == FragInline && f.Node == id {
			cont = append(cont, f.Continued)
		}
		for _, c := range f.Children {
			walk(c)
		}
	}
	walk(p.root)
	if len(cont) != 3 || !cont[0] || !cont[1] || cont[2] {
		t.Errorf("continued flags of the pieces: %v, want [true true false]", cont)
	}
}
