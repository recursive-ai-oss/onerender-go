package onerender

import (
	"strings"
	"testing"
)

// A generated box of a visited link inherits the visited text colour and the
// colours that follow currentcolor; an unvisited link keeps its own.
func TestVisitedGeneratedContentTakesVisitedColour(t *testing.T) {
	const src = `<style>a{color:#00f}a:visited{color:#0f0}
a::before{content:"";display:inline-block;width:10px;height:10px;background:currentcolor}
a::after{content:"";display:inline-block;width:10px;height:10px;border:3px solid}</style>
<body style="margin:0"><a id=seen href="/seen"></a><br><a id=new href="/new"></a>`
	p := NewPage(Options{Width: 200, Height: 100, Fonts: loadTestFonts(t), BaseURL: "http://x.test/"})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	p.SetVisitedURLs([]string{"http://x.test/seen"})
	p.Layout()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var greens, blues int
	for _, it := range l.Items() {
		switch {
		case it.Kind == ItemFillRect && it.Paint.Color == (Color{0, 1, 0, 1}):
			greens++
		case it.Kind == ItemFillRect && it.Paint.Color == (Color{0, 0, 1, 1}):
			blues++
		}
	}
	if greens != 1 || blues != 1 {
		t.Errorf("%d green and %d blue ::before boxes, want one of each", greens, blues)
	}
	pseudo := p.Tree().PseudoNode(byID(t, p, "seen"), PseudoAfter)
	if c := p.Tree().Style(pseudo).BorderColor[0]; c != (Color{0, 1, 0, 1}) {
		t.Errorf("::after border colour %v follows currentcolor, want the visited green", c)
	}
}

// The caret colour is one of the colours a visited link may change.
func TestVisitedCaretColour(t *testing.T) {
	const src = `<style>a:visited{caret-color:#0f0}a{caret-color:#00f}</style><body><a href="/seen"><div id=ed contenteditable>x</div></a>`
	p := NewPage(Options{Width: 200, Height: 100, Fonts: loadTestFonts(t), BaseURL: "http://x.test/"})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	ed := byID(t, p, "ed")
	if c := p.caretColorOf(ed); c != (Color{0, 0, 1, 1}) {
		t.Errorf("unvisited caret colour %v", c)
	}
	p.SetVisitedURLs([]string{"http://x.test/seen"})
	p.Layout()
	if c := p.caretColorOf(ed); c != (Color{0, 1, 0, 1}) {
		t.Errorf("visited caret colour %v, want green", c)
	}
}

// Fill and stroke of an svg inside a visited link follow the visited pass.
func TestVisitedSVGFillAndStroke(t *testing.T) {
	const src = `<style>a{fill:#00f;stroke:#00f}a:visited{fill:#0f0;stroke:#f00}</style><body><a href="/seen"><svg id=r width=20 height=20><rect width=10 height=10 /></svg></a>`
	p := NewPage(Options{Width: 200, Height: 100, Fonts: loadTestFonts(t), BaseURL: "http://x.test/"})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	r := byID(t, p, "r")
	before, _ := p.svgCascade(r)
	p.SetVisitedURLs([]string{"http://x.test/seen"})
	p.Layout()
	after, _ := p.svgCascade(r)
	if before == after {
		t.Errorf("the svg style did not change with the link's state: %q", after)
	}
	if !strings.Contains(after, "fill:") || !strings.Contains(after, "stroke:") {
		t.Errorf("visited svg style %q, want the visited fill and stroke", after)
	}
}

// A rule written for the generated box of a visited link applies to it, with
// colours only: the box's width stays the unvisited one. The marker of a list
// item that is a link follows its own :visited rule as well.
func TestVisitedPseudoElementOwnRule(t *testing.T) {
	const src = `<style>a.b::before{content:"";display:inline-block;width:10px;height:10px;background:#00f}
a.b:visited::before{background:#0f0;width:30px}
a.m{display:list-item;list-style:disc inside}
a.m::marker{color:#00f}a.m:visited::marker{color:#0f0}</style>
<body style="margin:0"><a class=b id=seen href="/seen"></a><br><a class=b id=new href="/new"></a><a class=m id=ms href="/seen">x</a><a class=m id=mn href="/new">x</a>`
	p := NewPage(Options{Width: 200, Height: 100, Fonts: loadTestFonts(t), BaseURL: "http://x.test/"})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	p.SetVisitedURLs([]string{"http://x.test/seen"})
	p.Layout()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var greens, blues int
	for _, it := range l.Items() {
		if it.Kind != ItemFillRect {
			continue
		}
		switch it.Paint.Color {
		case Color{0, 1, 0, 1}:
			greens++
			if w := it.Rect.W; w != 10 {
				t.Errorf("visited box is %v wide, want 10 (only colours change)", w)
			}
		case Color{0, 0, 1, 1}:
			blues++
		}
	}
	if greens != 1 || blues != 1 {
		t.Errorf("%d green and %d blue boxes, want one of each", greens, blues)
	}
	for id, want := range map[string]Color{"ms": {0, 1, 0, 1}, "mn": {0, 0, 1, 1}} {
		m := p.Tree().PseudoNode(byID(t, p, id), PseudoMarker)
		if m == NoNode {
			t.Fatalf("%s has no marker", id)
		}
		if got := p.Tree().Style(m).Color; got != want {
			t.Errorf("marker of %s is %v, want %v", id, got, want)
		}
	}
}
