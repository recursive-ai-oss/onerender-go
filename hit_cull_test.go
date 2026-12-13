package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

var hitRowStyles = []string{
	"height:24px",
	"height:30px;margin-top:-6px",
	"height:20px;position:relative;top:%dpx",
	"height:40px;overflow:hidden",
	"height:16px;float:left;width:50%%",
	"height:24px;transform:translateY(%dpx)",
	"height:18px;position:absolute;top:%dpx;left:%dpx;width:60px",
	"height:12px;box-shadow:0 0 %dpx red",
	"height:24px;opacity:.5",
	"height:22px;pointer-events:none",
}

// hitRowStyle is mostly a plain row, now and then one the search for the
// visible run has to keep wherever it lies.
func hitRowStyle(r *rand.Rand, every int) string {
	st := hitRowStyles[0]
	if r.Intn(every) == 0 {
		st = hitRowStyles[r.Intn(len(hitRowStyles))]
	}
	if strings.Contains(st, "%d") {
		st = fmt.Sprintf(st, r.Intn(300), r.Intn(300))
	}
	return st
}

func hitRowsPage(r *rand.Rand, n, every int) string {
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0">`)
	for i := range n {
		st := hitRowStyle(r, every)
		fmt.Fprintf(&sb, `<div id=r%d style="%s">row %d <span>x</span></div>`, i, st, i)
	}
	return sb.String()
}

// TestHitIndexLongBlockEqualsFullScan checks the hit items of a block with
// thousands of children, built from the run of children near the viewport,
// against a scan of every child, across scrolls, resizes and edits.
func TestHitIndexLongBlockEqualsFullScan(t *testing.T) {
	seeds := 12
	if testing.Short() {
		seeds = 4
	}
	for seed := range seeds {
		r := rand.New(rand.NewSource(int64(500 + seed)))
		n := 400 + r.Intn(300)
		p := newTestPage(t, hitRowsPage(r, n, 40), 500, 300)
		doc := p.doc
		check := func(step int, what string) {
			t.Helper()
			for range 30 {
				x, y := float64(r.Intn(520)-10), float64(r.Intn(320)-10)
				got, want := fmt.Sprint(p.ElementsFromPoint(x, y)), fmt.Sprint(hitFullScan(p, x, y))
				if got != want {
					t.Fatalf("seed %d step %d (%s) at (%v, %v): kept items give %s, a full scan %s", seed, step, what, x, y, got, want)
				}
			}
		}
		check(-1, "load")
		for step := range 16 {
			var what string
			switch r.Intn(4) {
			case 0, 1:
				p.ScrollTo(p.tree.root, 0, float64(r.Intn(n*20)))
				what = "scroll"
			case 2:
				id := fmt.Sprintf("r%d", r.Intn(n))
				style := hitRowStyle(r, 40)
				ed := doc.Edit()
				if err := ed.SetAttribute(p.DOMNode(byID(t, p, id)), "style", style); err != nil {
					t.Fatal(err)
				}
				cs := ed.Commit()
				if _, err := p.Update(cs.New, cs); err != nil {
					t.Fatal(err)
				}
				doc = cs.New
				what = id + " " + style
			case 3:
				p.SetViewport(float64(250+r.Intn(300)), float64(150+r.Intn(300)))
				what = "viewport"
			}
			check(step, what)
		}
	}
}

// BenchmarkHitAfterEditLong answers one point query after each edit of a long
// page, so the hit items are made afresh every time. Only the query is timed. Only the query is timed. Only the query is timed. Only the query is timed. Only the query is timed. Only the query is timed. Only the query is timed. Only the query is timed.
func BenchmarkHitAfterEditLong(b *testing.B) {
	p := newTestPage(b, hitRowsPage(rand.New(rand.NewSource(1)), 8000, 1<<30), 800, 600)
	id := byID(b, p, "r7")
	doc := p.doc
	_ = p.ElementFromPoint(30, 12)
	b.ReportAllocs()
	i := 0
	b.ResetTimer()
	b.StopTimer()
	for range b.N {
		i++
		ed := doc.Edit()
		if err := ed.SetAttribute(p.DOMNode(id), "style", fmt.Sprintf("height:%dpx;margin:0", 20+i%2)); err != nil {
			b.Fatal(err)
		}
		cs := ed.Commit()
		if _, err := p.Update(cs.New, cs); err != nil {
			b.Fatal(err)
		}
		doc = cs.New
		p.Layout()
		b.StartTimer()
		if p.ElementFromPoint(30, 12) == 0 {
			b.Fatal("nothing under the point")
		}
		b.StopTimer()
	}
}
