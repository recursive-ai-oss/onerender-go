package onerender

import "testing"

// text-wrap-style: balance keeps the greedy line count but evens the lines out
// (CSS Text 4 section 5.2): in a box 11 characters wide, "aaa bbb ccc ddd"
// breaks after "bbb" rather than after "ccc".
func TestTextWrapBalanceEvensLines(t *testing.T) {
	page := func(style string) *Page {
		return newTestPage(t, `<body style="margin:0;font:10px/10px monospace"><div style="width:70px;text-wrap:`+style+`">aaa bbb <span id=c>ccc</span> <span id=d>ddd</span></div>`, 800, 600)
	}
	if c := rectOf(t, page("wrap"), "c"); c.Y > 1 {
		t.Errorf("greedy puts ccc on line 2 (y=%v)", c.Y)
	}
	p := page("balance")
	if c := rectOf(t, p, "c"); c.Y < 9 {
		t.Errorf("balanced text keeps ccc on line 1 (y=%v)", c.Y)
	}
	if c, d := rectOf(t, p, "c"), rectOf(t, p, "d"); d.Y != c.Y {
		t.Errorf("ccc and ddd are on different lines: %v %v", c.Y, d.Y)
	}
}

// A colour stop given as calc() in em is measured with the element's own font
// size (CSS Images 3 section 3.4, Values 4 section 6.1).
func TestGradientStopCalcEm(t *testing.T) {
	p := newTestPage(t, `<body><div id=a style="font-size:30px;width:100px;height:100px;background:linear-gradient(blue calc(2em), yellow)"></div>`, 800, 600)
	g := p.Tree().Style(byID(t, p, "a")).Paint.Layers[0].Image.Gradient
	if g == nil || len(g.Stops) != 2 || !g.Stops[0].HasPos {
		t.Fatalf("gradient = %+v", g)
	}
	if l := g.Stops[0].Pos; l.Kind != LengthPx || !near(l.Px, 60) {
		t.Errorf("stop position = %+v, want 60px", l)
	}
}

// The space between an ideograph and a letter belongs to the ideograph even
// when the letter is in a neighbouring inline box (CSS Text 4 section 8.3).
func TestAutospaceAcrossInlineBoxes(t *testing.T) {
	w := func(mode string) float64 {
		p := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:20px monospace;text-autospace:`+mode+`"><div><b id=a>永</b><i>abc</i></div>`, 800, 600)
		return rectOf(t, p, "a").W
	}
	if d := w("normal") - w("no-autospace"); !near(d, 2.5) {
		t.Errorf("the ideograph box grew by %v, want 2.5", d)
	}
}

// A ruby container with line-height: normal is as tall as its lines, which
// hold the content areas of every font the text fell back to, so it matches a
// block holding the same text (CSS Ruby 1 section 3.1).
func TestRubyContainerNormalLineHeight(t *testing.T) {
	p := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:22px sans-serif"><div id=b>abc永</div><div id=r style="display:ruby">abc永</div>`, 800, 600)
	if b, r := rectOf(t, p, "b"), rectOf(t, p, "r"); !near(b.H, r.H) {
		t.Errorf("block %v high, ruby container %v", b.H, r.H)
	}
}

// In the sideways writing modes text-orientation and text-combine-upright have
// no effect: characters stay sideways and nothing is combined (CSS Writing
// Modes 4 sections 5.1 and 9.1).
func TestSidewaysIgnoresOrientationAndCombine(t *testing.T) {
	p := newTestPage(t, `<body style="writing-mode:sideways-lr"><div id=a style="text-orientation:upright;text-combine-upright:all">12</div>`, 800, 600)
	st := p.Tree().Style(byID(t, p, "a"))
	if st.TextOrientation != TextOrientationSideways || st.TextCombine != TextCombineUprightNone {
		t.Errorf("orientation %v, combine %v", st.TextOrientation, st.TextCombine)
	}
}

// The space text-autospace puts between an ideograph and a letter is dropped
// when the line breaks there, so four ideographs of 40px fit a 164px line
// although the space after the fourth would not.
func TestAutospaceDroppedAtLineBreak(t *testing.T) {
	p := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:40px/40px Ahem;text-autospace:normal"><div style="width:164px"><span id=a>国国国国</span><span id=b>X</span>国</div>`, 800, 600)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); a.Y != 0 || b.Y < 39 {
		t.Errorf("ideographs at y=%v, letter at y=%v; want one line and the letter on the next", a.Y, b.Y)
	}
}

// Balancing applies to the lines a clamp keeps: a block inside a clamped one
// that the clamp leaves whole is balanced like any other.
func TestTextWrapBalanceInsideClampedBlock(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:10px/10px monospace"><div style="line-clamp:3;width:70px"><div style="text-wrap:balance">aaa bbb <span id=c>ccc</span> ddd</div></div>`, 800, 600)
	if c := rectOf(t, p, "c"); c.Y < 1 {
		t.Errorf("ccc stayed on line 1 (y=%v): the block was not balanced", c.Y)
	}
}
