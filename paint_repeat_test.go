package onerender

import (
	"math/rand"
	"testing"
)

// Painting again into the list the last paint filled gives what a fresh page
// paints, whether or not anything changed in between: an unchanged page is
// not repainted, and every kind of change is.
func TestRepaintIntoSameListEqualsFreshPaint(t *testing.T) {
	seeds := 60
	if testing.Short() {
		seeds = 15
	}
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		src := genPaintPage(r, 6+r.Intn(14)) + `<div style="height:900px"></div>`
		doc := parseHTML(t, src)
		p := NewPage(Options{Width: 480, Height: 360, Fonts: loadTestFonts(t)})
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		l := NewDisplayList()
		w, h := 480.0, 360.0
		for step := 0; step < 6; step++ {
			switch r.Intn(5) {
			case 0: // nothing
			case 1:
				p.SetScroll(0, float64(r.Intn(200)))
			case 2:
				w, h = float64(300+r.Intn(300)), float64(200+r.Intn(300))
				p.SetViewport(w, h)
			case 3:
				// touching the list by hand must make the next paint start over
				l.Clear()
			case 4:
				ed := doc.Edit()
				for n := range doc.DocumentElement().Descendants() {
					if n.TagName() == "div" {
						_ = ed.SetAttribute(n, "style", paintDecls[r.Intn(len(paintDecls))])
						break
					}
				}
				cs := ed.Commit()
				doc = cs.New
				if _, err := p.Update(doc, cs); err != nil {
					t.Fatal(err)
				}
			}
			if err := p.Paint(l, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
			full := NewPage(Options{Width: w, Height: h, Fonts: loadTestFonts(t)})
			if err := full.LoadDocument(doc); err != nil {
				t.Fatal(err)
			}
			full.SetScroll(p.scrollX, p.scrollY)
			want := paintList(t, full)
			if !listsEqual(t, l, want) {
				t.Fatalf("seed %d step %d: repaint differs from a fresh paint\n%s", seed, step, src)
			}
		}
	}
}

func TestPaintSkipsUnchangedPage(t *testing.T) {
	p := newTestPage(t, `<body><div style="background:#c00;height:30px">x</div>`, 300, 200)
	l := NewDisplayList()
	_ = p.Paint(l, PaintOptions{})
	n := l.stamp
	_ = p.Paint(l, PaintOptions{})
	if l.stamp != n {
		t.Error("an unchanged page was painted again")
	}
	p.SetScroll(0, 0) // same offsets: still unchanged
	_ = p.Paint(l, PaintOptions{})
	if l.stamp != n {
		t.Error("a scroll to the same offsets repainted")
	}
	l.FillRect(MakeItemID(9, 9, 9), Rect{0, 0, 1, 1}, SolidPaint(Color{}))
	_ = p.Paint(l, PaintOptions{})
	if l.Len() > 0 && l.Find(MakeItemID(9, 9, 9)) >= 0 {
		t.Error("a list changed by hand was not painted over")
	}
}
