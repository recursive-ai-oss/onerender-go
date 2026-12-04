package onerender

import "testing"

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
	// justify-all is not a keyword browsers know: the line stays start-aligned.
	if r := rectOf(t, p, "sa"); r.W > 149 {
		t.Errorf("justify-all justified the line: %v", r)
	}
	if r := rectOf(t, p, "sb"); r.W > 149 {
		t.Errorf("text-justify: none still justified: %v", r)
	}
	// match-parent under an end-aligned right-to-left parent: left edge.
	if r := rectOf(t, p, "sc"); !near(r.X, 0) {
		t.Errorf("match-parent under end/rtl at x %v, want 0", r.X)
	}
	// Under a start-aligned parent a right-to-left child is start-aligned: right edge.
	if r := rectOf(t, p, "sd"); !near(r.X+r.W, 150) {
		t.Errorf("match-parent in an rtl block ends at %v, want 150", r.X+r.W)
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
