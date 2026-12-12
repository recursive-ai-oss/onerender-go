package onerender

import (
	"fmt"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

const transformPageHTML = `<body style="margin:0;font:16px/20px 'Liberation Sans'">` +
	`<div id=box style="overflow:auto;width:200px;height:120px;border:1px solid">` +
	`<div id=m style="width:40px;height:30px;margin:10px;background:#cde;transform:translate(5px,5px);outline:2px solid red">moving</div>` +
	`<p>text below</p></div><div id=after>after</div></body>`

func transformPage(t testing.TB) *Page {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(transformPageHTML))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	dumpList(p)
	return p
}

// dumpScrolls lists the scrolling members of every element: a transform that
// moves a box can change the scrollable overflow of the containers above it.
func dumpScrolls(p *Page) string {
	var sb strings.Builder
	t := p.Tree()
	var walk func(n NodeID, depth int)
	walk = func(n NodeID, depth int) {
		if depth > 600 {
			return
		}
		if t.Kind(n) == NodeElement {
			m, ok := p.ScrollMetrics(n)
			fmt.Fprintf(&sb, "%d <%s> %v %+v\n", depth, t.Tag(n), ok, m)
		}
		for c := t.FirstChild(n); c != NoNode; c = t.NextSibling(c) {
			walk(c, depth+1)
		}
	}
	if r := t.Root(); r != NoNode {
		walk(r, 0)
	}
	return sb.String()
}

// A transform that replaces another one, and an outline's width and offset,
// repaint without laying out again; a transform that would change what a
// scroll container can scroll to lays out, and either way the page equals a
// fresh one with the final style.
func TestTransformAndOutlineRestyleWithoutLayout(t *testing.T) {
	cases := []struct {
		name   string
		edit   func(*Style)
		layout bool
	}{
		{"move", func(s *Style) { s.Transform = "translate(20px, 30px)" }, false},
		{"rotate", func(s *Style) { s.Transform = "rotate(15deg)" }, false},
		{"outline width", func(s *Style) { s.Paint.Outline.Width = 7 }, false},
		{"outline offset", func(s *Style) { s.Paint.Outline.Offset = 4 }, false},
		{"into overflow", func(s *Style) { s.Transform = "translate(0, 400px)" }, true},
		{"from nothing", func(s *Style) { s.Transform = "" }, true},
	}
	for _, c := range cases {
		p := transformPage(t)
		m := byID(t, p, "m")
		st := *p.Tree().Style(m)
		c.edit(&st)
		g0 := p.paintGen
		p.work = 0
		p.Tree().SetStyle(m, &st)
		p.Layout()
		relaid := p.work > 0
		got, gotList, gotScroll := dumpGeometry(p), dumpList(p), dumpScrolls(p)
		if relaid != c.layout {
			t.Errorf("%s: laid out again = %v, want %v", c.name, relaid, c.layout)
		}
		if !c.layout && p.paintGen == g0 {
			t.Errorf("%s: did not take the paint-only path", c.name)
		}
		fresh := transformPage(t)
		fm := byID(t, fresh, "m")
		fst := *fresh.Tree().Style(fm)
		c.edit(&fst)
		fresh.Tree().SetStyle(fm, &fst)
		if want := dumpGeometry(fresh); got != want {
			t.Errorf("%s: geometry differs from a fresh page\n%s", c.name, firstDiff(got, want))
		}
		if want := dumpList(fresh); gotList != want {
			t.Errorf("%s: display list differs from a fresh page\n%s", c.name, firstDiff(gotList, want))
		}
		if want := dumpScrolls(fresh); gotScroll != want {
			t.Errorf("%s: scroll metrics differ from a fresh page\n%s", c.name, firstDiff(gotScroll, want))
		}
	}
}

// Moving a transformed box and widening its outline cost no more than a
// recolouring that a patch of the list does not take (one that also changes
// the opacity, which adds a scope): the restyle itself allocates
// nothing. A plain recolouring is patched in place and costs less still, see
// TestRecolouringDoesNotAllocate.
func TestTransformRestyleDoesNotAllocate(t *testing.T) {
	p := transformPage(t)
	m := byID(t, p, "m")
	a := *p.Tree().Style(m)
	moved, tinted := a, a
	moved.Transform = "translate(12px, 9px)"
	moved.Paint.Outline.Width = 5
	tinted.BackgroundColor = Color{R: 1, A: 1}
	tinted.Opacity = 0.5
	l := NewDisplayList()
	measure := func(alt *Style) float64 {
		styles := [2]*Style{&a, alt}
		i := 0
		frame := func() {
			i ^= 1
			p.Tree().SetStyle(m, styles[i])
			if err := p.Paint(l, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		for range 20 {
			frame()
		}
		p.work = 0
		n := testing.AllocsPerRun(50, frame)
		if p.work != 0 {
			t.Error("frames laid out again")
		}
		return n
	}
	if got, base := measure(&moved), measure(&tinted); got > base {
		t.Errorf("%v allocations per moved frame, %v per recoloured frame", got, base)
	}
}
