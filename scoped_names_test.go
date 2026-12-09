package onerender

import "testing"

// The ::marker of a ::before or ::after that is a list item takes the
// originating element's attributes for attr() and its own colour (CSS
// Pseudo-Elements 4 section 4.1).
func TestMarkerOfAfterPseudo(t *testing.T) {
	p := newTestPage(t, `<style>div::after{content:"World";display:list-item}div::after::marker{content:attr(data-mark, "failed ");color:rgb(0,0,255)}
div::before{content:"B";display:list-item;list-style:decimal}</style><div id=d data-mark="PASS ">Hello</div>`, 400, 200)
	d := byID(t, p, "d")
	after := p.Tree().PseudoNode(d, PseudoAfter)
	m := p.Tree().PseudoNode(after, PseudoMarker)
	if after == NoNode || m == NoNode {
		t.Fatalf("after %v, marker %v", after, m)
	}
	txt := p.Tree().FirstChild(m)
	if got := p.Tree().Text(txt); got != "PASS " {
		t.Errorf("marker text %q, want PASS", got)
	}
	if c := p.Tree().Style(m).Color; c != (Color{0, 0, 1, 1}) {
		t.Errorf("marker colour %v, want blue", c)
	}
	before := p.Tree().PseudoNode(d, PseudoBefore)
	bm := p.Tree().PseudoNode(before, PseudoMarker)
	if bm == NoNode || p.Tree().Text(p.Tree().FirstChild(bm)) != "1. " {
		t.Errorf("the marker of ::before did not take its own list-style-type")
	}
	// The generated text stays after the marker.
	if first := p.Tree().FirstChild(after); first != m {
		t.Errorf("first child of ::after is %v, want the marker %v", first, m)
	}
}

// An animated value of an inherited property reaches the descendants that
// inherit it (CSS Animations 1 section 3), and goes again with the animation.
func TestAnimatedInheritedValueReachesChildren(t *testing.T) {
	p := newTestPage(t, `<style>@keyframes k{from{color:rgb(255,0,0)}to{color:rgb(0,0,255)}}
#u{animation:k 1s linear forwards}b{color:rgb(0,255,0)}</style><div id=u><span id=s>x</span><b id=b>y</b></div>`, 400, 200)
	red := Color{1, 0, 0, 1}
	if got := p.Tree().Style(byID(t, p, "s")).Color; got != red {
		t.Fatalf("child colour at time 0 is %v, want red", got)
	}
	p.SetTime(500)
	p.Layout()
	if got, want := p.Tree().Style(byID(t, p, "s")).Color, p.Tree().Style(byID(t, p, "u")).Color; got == red || got != want {
		t.Errorf("child colour %v, want the animated %v", got, want)
	}
	p.SetTime(5000)
	p.Layout()
	if got := p.Tree().Style(byID(t, p, "s")).Color; got != (Color{0, 0, 1, 1}) {
		t.Errorf("child colour at the end %v, want blue", got)
	}
	if got := p.Tree().Style(byID(t, p, "b")).Color; got != (Color{0, 1, 0, 1}) {
		t.Errorf("a child that sets its own colour took the animated one: %v", got)
	}
}

// @font-face in a shadow tree names its family for that tree only (CSS
// Shadow 1 section 4.2).
func TestShadowTreeFontFace(t *testing.T) {
	fonts := &Fonts{}
	if _, err := fonts.Add(readTestFont(t, "LiberationSans-Regular.ttf")); err != nil {
		t.Fatal(err)
	}
	mono := readTestFont(t, "LiberationMono-Regular.ttf")
	html := `<div id=h><template shadowrootmode=open><style>@font-face{font-family:M;src:url(m.ttf)}p{font:20px M}</style><p><span id=in>0000</span></p></template></div>
<p style="font:20px M"><span id=out>0000</span></p>`
	p := pageWith(t, fonts, func(u string) ([]byte, bool) { return mono, u == "m.ttf" }, html)
	if w := rectOf(t, p, "in").W; !near(w, 48.0078) {
		t.Errorf("a family of the shadow tree's own @font-face: width %v, want 48", w)
	}
	if w := rectOf(t, p, "out").W; near(w, 48.0078) {
		t.Errorf("the face of a shadow tree leaked into the document")
	}
}

// ::before and ::after of ::slotted() and ::part() make boxes on the slotted
// and the exported elements (CSS Scoping 1 section 3.2, CSS Shadow Parts 1).
func TestSlottedAndPartPseudoElements(t *testing.T) {
	p := newTestPage(t, `<div id=h><template shadowrootmode=open><style>::slotted(span)::before{content:"["}p::after{content:"]"}</style><slot></slot><p part=x id=in>x</p></template><span id=s>y</span></div><style>#h::part(x)::before{content:"<"}</style>`, 400, 200)
	if p.Tree().PseudoNode(byID(t, p, "s"), PseudoBefore) == NoNode {
		t.Errorf("no ::before on the slotted element")
	}
	in := byID(t, p, "in")
	if p.Tree().PseudoNode(in, PseudoBefore) == NoNode || p.Tree().PseudoNode(in, PseudoAfter) == NoNode {
		t.Errorf("no ::before from ::part() or ::after from the shadow sheet")
	}
}

// An @position-try rule in a shadow tree's sheet applies to a slotted
// element's ::after: the sheets of shadow trees count when deciding that the
// document uses anchor positioning.
func TestPositionTryInShadowSheet(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}#h{position:relative}.foo{width:100px;height:100px}.foo::after{display:block;width:100px;height:100px;content:""}</style>
<div id=h><template shadowrootmode=open><style>@position-try --t{left:0px}::slotted(.foo)::after{position:absolute;left:999999px;position-try-fallbacks:--t}</style><slot></slot></template><div class=foo id=f></div></div>`, 400, 300)
	after := p.Tree().PseudoNode(byID(t, p, "f"), PseudoAfter)
	r := p.Rects(after)
	if len(r) != 1 || r[0].X != 0 {
		t.Errorf("::after rects %v, want one at x=0", r)
	}
}
