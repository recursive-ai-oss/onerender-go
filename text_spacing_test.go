package onerender

import "testing"

// Letter-spacing goes between characters of the element that specifies it:
// the last character of a nested element takes the spacing of the element
// around it, and a line does not carry the spacing after its last character
// (CSS Text 3 section 8.2).
func TestLetterSpacingStopsAtElementEdges(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:10px monospace">`+
		`<div style="width:max-content" id=a>a<span style="letter-spacing:10px">aa</span>a</div>`+
		`<div style="width:max-content" id=b>a<span style="letter-spacing:10px">a</span>a</div>`+
		`<div style="width:max-content;letter-spacing:10px" id=c>aa</div>`, 800, 600)
	ch := rectOf(t, p, "b").W / 3
	if w := rectOf(t, p, "a").W; !near(w, 4*ch+10) {
		t.Errorf("nested spacing: width %v, want %v", w, 4*ch+10)
	}
	if w := rectOf(t, p, "b").W; !near(w, 3*ch) {
		t.Errorf("a single character takes no spacing: width %v, want %v", w, 3*ch)
	}
	if w := rectOf(t, p, "c").W; !near(w, 2*ch+10) {
		t.Errorf("no spacing after the last character: width %v, want %v", w, 2*ch+10)
	}
}

// Preserved spaces that hang past the end of a wrapped line do not make a
// scroll container scroll sideways (CSS Text 3 section 4.1.3).
func TestHangingSpacesAddNoScrollableOverflow(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:10px monospace"><div id=s style="width:100px;overflow:auto;white-space:pre-wrap">0123456789<span>            </span>abc</div>`+
		`<div id=t style="width:100px;overflow:auto;white-space:pre">0123456789<span>            </span>abc</div>`, 400, 300)
	m, _ := p.ScrollMetrics(byID(t, p, "s"))
	if m.ScrollWidth > m.ClientWidth {
		t.Errorf("hanging spaces scroll: scroll width %d, client width %d", m.ScrollWidth, m.ClientWidth)
	}
	if m, _ := p.ScrollMetrics(byID(t, p, "t")); m.ScrollWidth <= m.ClientWidth {
		t.Errorf("unwrapped text must still scroll: scroll width %d, client width %d", m.ScrollWidth, m.ClientWidth)
	}
}

// An ideographic space at the end of a line hangs whether or not the line has
// room for it, and the preserved spaces before it hang with it (CSS Text 3
// section 4.1.3), so the text before them sits at the line's end edge.
func TestIdeographicSpaceHangsUnconditionally(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:25px/1 Ahem"><div style="width:125px;text-align:right"><span id=x>X</span>&#x3000;</div>`+
		`<div style="width:125px;text-align:right"><span id=y style="white-space:pre-wrap">X  </span>&#x3000;</div>`, 400, 300)
	for _, id := range []string{"x", "y"} {
		if r := rectOf(t, p, id); !near(r.X, 100) {
			t.Errorf("%s: text starts at %v, want 100 (its end at the line edge)", id, r.X)
		}
	}
}

// A list marker is a unit of its own: no letter-spacing follows its last
// character, whether the marker sets the spacing or inherits it from the item.
func TestLetterSpacingStopsAtMarkerEnd(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:10px monospace"><ul style="float:left;margin:0;padding:0;list-style-position:inside;letter-spacing:10px">`+
		`<li id=b style="list-style-type:'ab'">c</li></ul>`+
		`<ul style="float:left;margin:0;padding:0;list-style-position:inside"><li id=c style="list-style-type:'ab'">c</li></ul>`, 800, 600)
	ch := rectOf(t, p, "c").W / 3
	if w := rectOf(t, p, "b").W; !near(w, 3*ch+10) {
		t.Errorf("inherited marker spacing: width %v, want %v (one gap inside the marker only)", w, 3*ch+10)
	}
}

// Text set in one upright cell takes no letter-spacing, so the spacing of its
// element does not leak onto the cell when other text follows (CSS Writing
// Modes 4 section 9.1).
func TestCombinedTextTakesNoLetterSpacingAtEdges(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px Ahem"><p style="writing-mode:vertical-rl;margin:0">`+
		`<span id=a style="text-combine-upright:all;letter-spacing:5px">12</span> x<br>`+
		`<span id=b style="text-combine-upright:all">12</span> x</p>`, 400, 400)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); !near(a.H, b.H) {
		t.Errorf("combined cell height %v with letter-spacing, %v without", a.H, b.H)
	}
}

// The content of a ruby base does not end the line, so ideographic spaces at
// its end still count when the base is centred over its annotation.
func TestRubyBaseKeepsTrailingIdeographicSpace(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px Ahem"><ruby><span id=x>X</span>&#x3000;&#x3000;<rt>AAAAAAAAAAAAAAAA</rt></ruby>`, 400, 300)
	// The annotation is 160px wide and the base 60px, centred: it starts at 50.
	if x := rectOf(t, p, "x").X; !near(x, 50) {
		t.Errorf("base text starts at %v, want 50", x)
	}
}
