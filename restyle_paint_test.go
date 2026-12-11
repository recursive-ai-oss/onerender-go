package onerender

import (
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

func recolourPage(t testing.TB) (*Page, NodeID) {
	t.Helper()
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0;font:16px/20px 'Liberation Sans';width:300px"><div id=e>`)
	for i := 0; i < 60; i++ {
		sb.WriteString("words that wrap over several lines ")
	}
	sb.WriteString(`<span id=s>inline</span> tail</div><p id=q>second</p>`)
	doc, err := onehtml.ParseBytes([]byte(sb.String()))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	return p, byID(t, p, "e")
}

// A change that only recolours a block must not shape or break its text
// again, and must not lay anything out: no length, font or text input to
// layout changed (CSS Text 3 section 5 and CSS Fonts 4 name what feeds
// shaping and line breaking).
func TestRecolouringDoesNotReshape(t *testing.T) {
	p, e := recolourPage(t)
	tr := p.Tree()
	base := *tr.Style(e)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	geom := dumpGeometry(p)
	shapes := p.ts.shapeCalls

	for name, edit := range map[string]func(*Style){
		"colour":      func(s *Style) { s.Color = Color{R: 1, A: 1} },
		"fill":        func(s *Style) { s.TextFill, s.HasTextFill = Color{G: 1, A: 1}, true },
		"background":  func(s *Style) { s.BackgroundColor = Color{B: 1, A: 1} },
		"outline":     func(s *Style) { s.Paint.Outline.Color = Color{R: 1, G: 1, A: 1} },
		"decoration":  func(s *Style) { s.Paint.Deco.Color = Color{R: 1, B: 1, A: 1} },
		"everything":  func(s *Style) { s.Color, s.BackgroundColor = Color{G: 0.5, A: 1}, Color{R: 0.5, A: 1} },
		"opacity":     func(s *Style) { s.Opacity = 0.25 },
		"transparent": func(s *Style) { s.BackgroundColor = Color{} },
	} {
		st := base
		edit(&st)
		tr.SetStyle(e, &st)
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if p.ts.shapeCalls != shapes {
			t.Errorf("%s: %d texts were shaped again", name, p.ts.shapeCalls-shapes)
		}
		if got := dumpGeometry(p); got != geom {
			t.Errorf("%s: geometry moved\n%s", name, firstDiff(got, geom))
		}
	}

	// A change that lays the block out again, with other line breaks, still
	// shapes nothing: the shaping of a text does not depend on its width.
	st := base
	st.Padding[1] = PxLength(60)
	tr.SetStyle(e, &st)
	p.Layout()
	if p.ts.shapeCalls != shapes {
		t.Errorf("a padding change shaped %d texts again", p.ts.shapeCalls-shapes)
	}
	if dumpGeometry(p) == geom {
		t.Error("a padding change moved nothing")
	}

	// What does feed shaping does reshape: the control that shows the counter
	// counts.
	serif := base
	serif.FontFamily = []string{"Liberation Serif"}
	tr.SetStyle(e, &serif)
	p.Layout()
	if p.ts.shapeCalls == shapes {
		t.Error("a font family change shaped nothing")
	}
}

// The painted result of an in-place recolouring is what a fresh page paints.
func TestRecolouringPaintsAsFresh(t *testing.T) {
	p, e := recolourPage(t)
	tr := p.Tree()
	base := *tr.Style(e)
	l := NewDisplayList()
	for i, c := range []Color{{R: 1, A: 1}, {G: 1, A: 0.5}, {B: 1, A: 1}} {
		st := base
		st.Color, st.BackgroundColor = c, Color{R: c.B, G: c.R, B: c.G, A: 1}
		tr.SetStyle(e, &st)
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		fresh, fe := recolourPage(t)
		fst := *fresh.Tree().Style(fe)
		fst.Color, fst.BackgroundColor = st.Color, st.BackgroundColor
		fresh.Tree().SetStyle(fe, &fst)
		if got, want := dumpList(p), dumpList(fresh); got != want {
			t.Fatalf("step %d: display list differs from a fresh page\n%s", i, firstDiff(got, want))
		}
	}
}

var recolourProps = [][2]string{
	{"color", "red"}, {"color", "#0a0"}, {"background-color", "#cde"}, {"background-color", "transparent"},
	{"outline", "2px solid green"}, {"outline-color", "purple"}, {"text-decoration", "underline"},
	{"text-decoration-color", "orange"}, {"-webkit-text-fill-color", "navy"}, {"opacity", "0.5"}, {"opacity", "1"}, {"color", "rgba(0,0,0,0.4)"},
	{"transform", "translate(7px, 3px)"}, {"transform", "translate(-40px, 90px)"}, {"transform", "rotate(20deg)"},
	{"transform", "scale(1.8)"}, {"transform", "translate(600px, 0)"}, {"transform", "none"},
	{"outline-width", "6px"}, {"outline-offset", "3px"}, {"outline", "1px dotted blue"},
}

// Random structures with recolouring edits mixed in: after every flush the
// geometry and display list equal those of a fresh build of the final tree.
func TestRecolouringIncrementalEqualsFull(t *testing.T) {
	seeds, steps := 60, 16
	if testing.Short() {
		seeds = 20
	}
	opts := Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)}
	fast := 0
	for seed := int64(1); seed <= int64(seeds); seed++ {
		g := &propGen{r: rand.New(rand.NewSource(seed)), noControls: true, rootEdits: true}
		b := NewBuilder(opts)
		for i := 0; i < steps; i++ {
			g.step(b)
			if _, err := b.Flush(); err != nil {
				t.Fatal(err)
			}
			dumpList(b.Page()) // lay out and paint, so the edits below are incremental
			for k := 1 + g.r.Intn(3); k > 0; k-- {
				if n, ok := g.element(b); ok {
					v := recolourProps[g.r.Intn(len(recolourProps))]
					b.SetProperty(n, v[0], v[1])
				}
			}
			before := b.Page().paintGen
			if _, err := b.Flush(); err != nil {
				t.Fatal(err)
			}
			got, gotList, gotScroll := dumpGeometry(b.Page()), dumpList(b.Page()), dumpScrolls(b.Page())
			fast += b.Page().paintGen - before
			fresh := copyBuilder(t, b, opts)
			if _, err := fresh.Flush(); err != nil {
				t.Fatal(err)
			}
			if want := dumpGeometry(fresh.Page()); got != want {
				t.Fatalf("seed %d step %d: geometry differs from a fresh build\n%s", seed, i, firstDiff(got, want))
			}
			if want := dumpList(fresh.Page()); gotList != want {
				t.Fatalf("seed %d step %d: display list differs from a fresh build\n%s", seed, i, firstDiff(gotList, want))
			}
			if want := dumpScrolls(fresh.Page()); gotScroll != want {
				t.Fatalf("seed %d step %d: scroll metrics differ from a fresh build\n%s", seed, i, firstDiff(gotScroll, want))
			}
		}
	}
	if fast == 0 {
		t.Error("no edit took the paint-only path")
	}
}

// The paint-only path costs nothing at steady state.
func TestRecolouringDoesNotAllocate(t *testing.T) {
	p, e := recolourPage(t)
	tr := p.Tree()
	a := *tr.Style(e)
	c := a
	c.BackgroundColor = Color{R: 1, A: 1}
	styles := [2]*Style{&a, &c}
	l := NewDisplayList()
	i := 0
	frame := func() {
		i ^= 1
		tr.SetStyle(e, styles[i])
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	for range 20 {
		frame()
	}
	if n := testing.AllocsPerRun(50, frame); n != 0 {
		t.Errorf("%v allocations per frame", n)
	}
}

// textOnlyPage is a page whose block #e holds one text node and nothing else.
func textOnlyPage(t testing.TB, repeat int) (*Page, NodeID) {
	t.Helper()
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0;font:16px/20px 'Liberation Sans';width:300px"><div id=e>`)
	for i := 0; i < repeat; i++ {
		sb.WriteString("words that wrap over several lines ")
	}
	sb.WriteString(`</div><p id=q>second</p>`)
	doc, err := onehtml.ParseBytes([]byte(sb.String()))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	dumpList(p)
	return p, byID(t, p, "e")
}
