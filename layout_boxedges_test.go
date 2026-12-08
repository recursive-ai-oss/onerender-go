package onerender

import (
	"fmt"
	"math"
	"testing"
)

func TestRTLBoxEdgesSitOnTheirPhysicalSide(t *testing.T) {
	// A right-to-left inline box keeps its start edge (margin, border,
	// padding) on the right even when the text inside is Latin and runs left to
	// right, and a left-to-right box in a right-to-left paragraph keeps it on
	// the left (observed in browsers).
	p := newTestPage(t, `<body style="margin:0;font:16px 'Liberation Sans'"><p id=p style="direction:rtl;width:400px;margin:0">ab <span id=s style="padding:0 20px 0 0;margin:0 4px;border:2px solid">cd</span> ef</p>
<p id=q style="width:400px;margin:0">ab <span id=t style="direction:rtl;padding:0 20px 0 0;margin:0 4px;border:2px solid">cd</span> ef</p>`, 800, 300)
	for _, id := range []string{"s", "t"} {
		b := rectOf(t, p, id)
		txt := p.TextRects(p.Tree().FirstChild(byID(t, p, id)))
		if len(txt) != 1 {
			t.Fatalf("%s: text rects %v", id, txt)
		}
		// Left padding is 0 and the border 2: the text starts 2px in.
		if got := txt[0].X - b.X; got < 1.99 || got > 2.01 {
			t.Errorf("%s: text starts %v from the box's left edge, want 2 (box %v)", id, got, b)
		}
	}
}

func TestDetailsWithoutSummaryShowsDefaultSummary(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/20px 'Liberation Sans'"><details id=d style="width:200px"><p>content</p></details><details id=o open style="width:200px"><p>content</p></details>`, 400, 300)
	if d := rectOf(t, p, "d"); !near(d.H, 20) {
		t.Errorf("closed details is %v tall, want the 20px default summary", d.H)
	}
	if o := rectOf(t, p, "o"); !near(o.H, 56) {
		t.Errorf("open details is %v tall, want summary plus content (56)", o.H)
	}
}

func TestSoftHyphenWrapsAtNarrowWidth(t *testing.T) {
	// Hyphenation opportunities must not be lost when no preserved tab is
	// involved: the text breaks at every soft hyphen that is needed.
	p := newTestPage(t, `<body style="margin:0;font:18px/21px 'Liberation Sans'"><div id=a style="width:60px">soft&shy;hyphen long&shy;word con&shy;sec&shy;tetur</div>`, 400, 300)
	if a := rectOf(t, p, "a"); !near(a.H, 147) {
		t.Errorf("height %v, want 7 lines of 21px", a.H)
	}
}

func TestTextAlignKeywordsOfBrowsers(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px 'Liberation Sans'"><div id=a style="width:150px;text-align:justify-all"><span id=sa>alpha beta gamma delta epsilon zeta eta theta</span></div>
<div id=b style="width:150px;text-align:justify;text-justify:none"><span id=sb>alpha beta gamma delta epsilon zeta eta theta</span></div>
<div style="width:150px;text-align:end;direction:rtl"><p style="margin:0" id=c><span id=sc>mp</span></p></div>
<div style="width:150px"><div id=d style="direction:rtl;text-align:match-parent"><span id=sd>mp</span></div></div>`, 400, 400)
	// justify-all justifies the line (CSS Text 3 section 7.1).
	if r := rectOf(t, p, "sa"); r.W < 149 {
		t.Errorf("justify-all left the line short: %v", r)
	}
	if r := rectOf(t, p, "sb"); r.W > 149 {
		t.Errorf("text-justify: none still justified: %v", r)
	}
	// match-parent under an end-aligned right-to-left parent: left edge.
	if r := rectOf(t, p, "sc"); !near(r.X, 0) {
		t.Errorf("match-parent under end/rtl at x %v, want 0", r.X)
	}
	// CSS Text 3 section 7.1: match-parent takes the parent's alignment with
	// start and end resolved against the parent's direction. The parent is
	// ltr and start-aligned, so the rtl child aligns to the left edge.
	if r := rectOf(t, p, "sd"); !near(r.X, 0) {
		t.Errorf("match-parent in an rtl block under an ltr start parent at x %v, want 0", r.X)
	}
}

func TestSelectWithoutAppearanceIsABareBox(t *testing.T) {
	// With appearance none a drop-down keeps no room for its arrow and no inner
	// padding: the width is the widest label and the height one line, both
	// plus the 1px border (observed in browsers).
	p := newTestPage(t, `<body style="margin:0;font:13.3333px 'Liberation Sans'"><select id=s style="appearance:none"><option>a</select>`, 400, 300)
	if r := rectOf(t, p, "s"); !near(r.W, 10) || !near(r.H, 17) {
		t.Errorf("select is %v x %v, want 10 x 17", r.W, r.H)
	}
}

func TestPreLineDropsSpacesBeforeLineBreak(t *testing.T) {
	// With white-space: pre-line the collapsible spaces before a preserved line
	// break are removed (CSS Text 3 section 4.1.1), so the first line is as wide
	// as its word.
	p := newTestPage(t, "<body style=\"margin:0;font:16px 'Liberation Sans'\"><div style=\"white-space:pre-line\"><span id=a>aaa    \n   bbb</span></div><div><span id=w>aaa</span></div>", 400, 300)
	txt := p.TextRects(p.Tree().FirstChild(byID(t, p, "a")))
	w := rectOf(t, p, "w")
	if len(txt) < 1 || !near(txt[0].W, w.W) {
		t.Errorf("first line rect %v, want width %v", txt, w.W)
	}
}

func TestImageAlignAttributeMiddleCentresOnBaseline(t *testing.T) {
	// align=middle on an image centres it on the baseline, align=absmiddle on
	// the line's middle (observed in browsers).
	p := newTestPage(t, `<body style="margin:0;font:16px 'Liberation Sans'"><div style="width:300px"><img id=a width=40 height=20 align=middle><img id=b width=40 height=20 align=absmiddle><img id=c width=40 height=20></div>`, 400, 300)
	a, c := rectOf(t, p, "a"), rectOf(t, p, "c")
	if !near(a.Y+a.H/2, c.Y+c.H) {
		t.Errorf("align=middle centre at %v, want the baseline %v", a.Y+a.H/2, c.Y+c.H)
	}
	if b := rectOf(t, p, "b"); near(b.Y, a.Y) {
		t.Errorf("absmiddle and middle sit alike at %v", b.Y)
	}
}

func TestHrPresentationalAttributes(t *testing.T) {
	// width, size and align on hr (HTML Standard section 15.3.3): half the
	// width, ten px in all, and pushed to the right edge.
	p := newTestPage(t, `<body style="margin:0"><hr id=h size=10 width=50% align=right>`, 400, 300)
	h := rectOf(t, p, "h")
	if !near(h.W, 202) || !near(h.H, 10) || !near(h.X+h.W, 400) {
		t.Errorf("hr is %v, want 202 x 10 at the right edge", h)
	}
}

func TestInlineBoxContinuationAfterBlockMakesNoEmptyFragment(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px 'Liberation Sans'"><span id=s><div>block in span</div></span><textarea>x</textarea>`, 400, 300)
	if s := rectOf(t, p, "s"); !near(s.H, 18) {
		t.Errorf("span is %v tall, want the 18px block alone", s.H)
	}
}

func TestFirstLetterInheritsFirstLineStyle(t *testing.T) {
	// The first letter sits inside the first line, so it takes the weight the
	// ::first-line rule sets (CSS Pseudo-Elements 4 section 3.2).
	plain := newTestPage(t, `<style>p::first-letter{font-size:32px}</style><body style="margin:0;font:16px 'Liberation Sans'"><p id=p>Lorem ipsum</p>`, 400, 300)
	bold := newTestPage(t, `<style>p::first-letter{font-size:32px}p::first-line{font-weight:bold}</style><body style="margin:0;font:16px 'Liberation Sans'"><p id=p>Lorem ipsum</p>`, 400, 300)
	w := func(p *Page) float64 { return p.TextRects(p.Tree().FirstChild(byID(t, p, "p")))[0].W }
	if !(w(bold) > w(plain)+0.5) {
		t.Errorf("first letter is %v wide with a bold first line, %v without", w(bold), w(plain))
	}
}

func TestBottomAlignedBoxTallerThanLinePushesTextDown(t *testing.T) {
	// A bottom-aligned box taller than the rest of the line grows the line
	// upward, so the text sits at the bottom (observed in browsers).
	p := newTestPage(t, `<body style="margin:0;font:16px/20px 'Liberation Sans'"><p style="margin:0" id=p>x<span id=s style="display:inline-block;width:20px;height:60px;vertical-align:bottom"></span></p>`, 400, 300)
	r, s := p.TextRects(p.Tree().FirstChild(byID(t, p, "p")))[0], rectOf(t, p, "s")
	if r.Y+r.H < s.Y+s.H-6 {
		t.Errorf("text %v is not at the bottom of the %v box", r, s)
	}
}

func TestPreservedTabsAreTextBoxesOfTheirOwn(t *testing.T) {
	// A run of preserved tabs is a text box of its own: the text of "a\t\tb" in
	// a pre is three boxes (observed in browsers).
	p := newTestPage(t, "<body style=\"margin:0;font:16px 'Liberation Sans'\"><pre id=p style=\"margin:0\">a\t\tb</pre>", 400, 300)
	if r := p.TextRects(p.Tree().FirstChild(byID(t, p, "p"))); len(r) != 3 {
		t.Errorf("%d text boxes %v, want 3", len(r), r)
	}
}

func TestContainmentSizesAndFormats(t *testing.T) {
	// Size containment gives an empty box's height; layout containment makes a
	// formatting context, so a child's margin stays inside (CSS Containment 2).
	p := newTestPage(t, `<body style="margin:0"><div id=a style="contain:size"><div style="height:50px"></div></div><div id=b style="contain:layout"><div style="margin-top:20px;height:10px"></div></div>`, 400, 300)
	if a := rectOf(t, p, "a"); !near(a.H, 0) {
		t.Errorf("size containment: height %v, want 0", a.H)
	}
	if b := rectOf(t, p, "b"); !near(b.H, 30) {
		t.Errorf("layout containment: height %v, want 30", b.H)
	}
}

func TestEnumAndInlineSizeContainmentParse(t *testing.T) {
	if containBits("inline-size")&ContainInlineSize == 0 || containBits("strict")&ContainSize == 0 {
		t.Error("contain keywords not read")
	}
}

func TestBoxDecorationBreakCloneInline(t *testing.T) {
	// With box-decoration-break: clone every line of a wrapped inline box
	// carries its margin, border and padding on both sides, and the lines
	// break as if the start edge had to fit (CSS Fragmentation 3 section 5.3;
	// observed in browsers).
	const html = `<body style="margin:0;font:16px/20px 'Liberation Sans'"><p style="width:150px;margin:0"><span id=%s style="padding:0 10px;border:3px solid;margin:0 6px;box-decoration-break:%s">Lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor</span></p>`
	slice := newTestPage(t, fmt.Sprintf(html, "s", "slice"), 400, 300)
	clone := newTestPage(t, fmt.Sprintf(html, "s", "clone"), 400, 300)
	sr, cr := slice.Rects(byID(t, slice, "s")), clone.Rects(byID(t, clone, "s"))
	if len(cr) != 6 {
		t.Fatalf("clone: %d line boxes %v, want 6", len(cr), cr)
	}
	for k, r := range cr {
		if !near(r.X, 6) {
			t.Errorf("clone line %d starts at %v, want 6 (the margin)", k, r.X)
		}
	}
	if len(sr) != 5 || !near(sr[1].X, 0) {
		t.Errorf("slice: %v, want 5 lines with later ones at x 0", sr)
	}
}

func TestBoxDecorationBreakCloneInColumns(t *testing.T) {
	// A cloned block cut by a column draws its top and bottom edges in every
	// column, so each column holds less of what is inside it.
	p := newTestPage(t, `<body style="margin:0"><div style="column-count:2;width:300px;column-gap:10px;column-fill:auto;height:50px"><div id=a style="box-decoration-break:clone;padding:5px;border:2px solid"><div id=b style="height:120px"></div></div></div>`, 400, 300)
	b := p.Rects(byID(t, p, "b"))
	if len(b) != 4 {
		t.Fatalf("inner box in %d columns %v, want 4", len(b), b)
	}
	for k, r := range b[:3] {
		if !near(r.H, 36) {
			t.Errorf("column %d holds %v of the inner box, want 36 (50 less both edges)", k, r.H)
		}
	}
}

func TestPreservedSpacesGetTextBoxesOfTheirOwn(t *testing.T) {
	// In pre-wrap the spaces that start a line after a preserved newline are
	// a text box of their own, and so are spaces left at a soft wrap; after a
	// soft wrap the leading spaces stay with the word (observed in browsers).
	p := newTestPage(t, "<body style=\"margin:0;font:16px/20px 'Liberation Sans'\"><div style=\"white-space:pre-wrap;width:60px\"><span id=a>aaa     bbb</span></div><div style=\"white-space:pre-wrap;width:200px\"><span id=b>  x\n  y</span></div>", 400, 300)
	rects := func(id string) []Rect { return p.TextRects(p.Tree().FirstChild(byID(t, p, id))) }
	if r := rects("a"); len(r) != 3 || !near(r[0].W+r[1].W, r[1].X+r[1].W) {
		t.Errorf("spaces at a wrap: %v, want the word, the spaces and the next line", r)
	}
	if r := rects("b"); len(r) != 4 || !near(r[0].W, r[2].W) {
		t.Errorf("leading spaces: %v, want two text boxes per line", r)
	}
}

func TestSoftHyphenShowsAsOwnTextBox(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/20px 'Liberation Sans'"><div style="width:80px"><span id=s>super&shy;cali&shy;fragilistic</span></div>`, 400, 300)
	r := p.TextRects(p.Tree().FirstChild(byID(t, p, "s")))
	if len(r) != 3 {
		t.Fatalf("text boxes %v, want the text, the hyphen and the second line", r)
	}
	if r[1].W < 4 || r[1].W > 7 {
		t.Errorf("hyphen box %v is not a hyphen wide", r[1])
	}
}

func TestTabBeforeTheNextStopIsNotASliver(t *testing.T) {
	// A tab that would be under half a space wide ends at the following
	// stop. "delta" ends 0.87px short of a stop at tab-size 8.
	p := newTestPage(t, "<body style=\"margin:0;font:16px 'Liberation Sans'\"><div style=\"white-space:pre\"><span id=s>delta\tx</span></div>", 400, 300)
	r := rectOf(t, p, "s")
	if r.W < 71.12 {
		t.Errorf("tab ended at the first stop: width %v, want over 71.12", r.W)
	}
}

func TestPreserveSpacesCollapsesLikeBrowsers(t *testing.T) {
	// white-space-collapse: preserve-spaces is not a value browsers accept,
	// so the text collapses and loses its trailing space.
	p := newTestPage(t, `<body style="margin:0;font:16px/20px 'Liberation Sans'"><div style="width:120px;white-space-collapse:preserve-spaces"><span id=s>  alpha   beta
  gamma   delta</span></div><div style="width:120px"><span id=n>  alpha   beta
  gamma   delta</span></div>`, 400, 300)
	if a, b := rectOf(t, p, "s"), rectOf(t, p, "n"); !near(a.W, b.W) || !near(a.H, b.H) {
		t.Errorf("preserve-spaces box %v differs from a collapsing one %v", a, b)
	}
}

func TestImageInputWithAltTakesItsBaselineFromTheAltText(t *testing.T) {
	// An image input without a picture, with alternative text, sits on the
	// baseline of that text, which falls below the box when the text wraps
	// under its icon. The line heights below were measured in a browser
	// with a 16px Arial strut.
	rows := []struct {
		input string
		line  float64
	}{
		{`<input type=image alt=img width=30 height=20>`, 32},
		{`<input type=image alt=img width=30 height=10>`, 32},
		{`<input type=image alt=img width=30 height=60>`, 60},
		{`<input type=image alt=img width=100 height=20>`, 22},
		{`<input type=image alt="" width=30 height=20>`, 24},
		{`<input type=image alt=img width=30 height=20 style="font-size:8px">`, 27},
		{`<input type=image alt=img width=30 height=20 style="font-size:32px">`, 49},
		{`<input type=image alt=img width=30 height=20 style="line-height:40px">`, 44},
		{`<input type=image alt=img width=30 height=20 style="box-sizing:border-box;border:3px solid;padding:2px">`, 37},
	}
	for _, r := range rows {
		p := newTestPage(t, `<!DOCTYPE html>`+`<body style="margin:0;font:16px/normal Arial,sans-serif"><div id=d>`+r.input+`</div>`, 400, 300)
		if d := rectOf(t, p, "d"); math.Abs(d.H-r.line) > 0.5 {
			t.Errorf("%s: line is %v tall, want %v", r.input, d.H, r.line)
		}
	}
}

func TestMultipleSelectOfOneRowSizesLikeADropDown(t *testing.T) {
	// A multiple select with size 1 is as wide as its longest label plus an
	// arrow, at least 4.58em of text wide, and its options have no boxes.
	p := newTestPage(t, `<body style="margin:8px;font:16px Arial"><div><select id=a multiple size=1><option id=o>a</select></div><div><select id=b multiple size=1><option>a much longer option text here</select></div>`, 400, 300)
	if a := rectOf(t, p, "a"); !near(a.W, 83) || !near(a.H, 19) {
		t.Errorf("short list is %v, want 83 x 19", a)
	}
	if b := rectOf(t, p, "b"); !near(b.W, 203) {
		t.Errorf("long list is %v wide, want 203", b.W)
	}
	if len(p.Rects(byID(t, p, "o"))) != 0 {
		t.Error("an option of a one-row multiple select has a box")
	}
}

// The default summary of a details element with no summary child paints its
// text, not only takes up room (HTML Standard section 15.5.4).
func TestDetailsWithoutSummaryPaintsDefaultSummary(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/20px 'Liberation Sans'"><details id=d>`, 400, 300)
	l := &DisplayList{}
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	runs := 0
	for _, it := range l.Items() {
		if it.Kind == ItemGlyphRun {
			runs++
		}
	}
	if runs != 1 {
		t.Errorf("a details element with no children painted %d glyph runs, want the one of its default summary", runs)
	}
}

// The default summary shows the disclosure marker a summary element has, shut
// for a closed details element and open for an open one.
func TestDefaultSummaryPaintsDisclosureMarker(t *testing.T) {
	for _, c := range []struct{ attr string }{{""}, {" open"}} {
		p := newTestPage(t, `<body style="margin:0"><details id=d`+c.attr+`>`, 400, 300)
		if r := rectOf(t, p, "d"); r.X != 0 || r.W != 400 {
			t.Errorf("details%s: marker moved the box to %v", c.attr, r)
		}
		l := &DisplayList{}
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		paths := 0
		for _, it := range l.Items() {
			if it.Kind == ItemFillPath {
				paths++
			}
		}
		if paths != 1 {
			t.Errorf("details%s: %d path items, want the one disclosure triangle", c.attr, paths)
		}
	}
}
