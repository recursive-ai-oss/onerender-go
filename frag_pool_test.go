package onerender

import (
	"os"
	"strings"
	"testing"
)

// Freed fragments show NaN geometry in every test, so a use after free fails.
func init() {
	for _, a := range os.Args {
		if strings.HasPrefix(a, "-test.bench") {
			return // benchmarks measure the pool as hosts run it
		}
	}
	styleClassVerify = true
	if os.Getenv("ONERENDER_LAZY_SWEEP") != "" {
		return // sweep as hosts do: only when the free list runs low
	}
	fragPoison, fragSweepAlways = true, true
}

// Once the page has seen both states of an edit, laying it out again in
// either state makes no new memory: the fragments, child lists, glyph runs
// and scratch of the layout it replaces are reused.
// The frame rows add a paint into a reused display list to each edit.
func TestTreeEditsAllocateNothingInSteadyState(t *testing.T) {
	if raceEnabled {
		t.Skip("allocation counts are not stable under the race detector")
	}
	p := newTestPage(t, uiPageHTML(125), 1000, 700)
	tr := p.Tree()
	row := byID(t, p, "r50")
	txt := tr.FirstChild(tr.FirstChild(row))
	if tr.Kind(txt) != NodeText {
		t.Fatal("row has no text")
	}
	normal := *tr.Style(row)
	hot := normal
	hot.BackgroundColor = Color{R: 0.87, G: 0.93, B: 1, A: 1}
	hot.Padding[3] = PxLength(20)
	tall := normal
	tall.Height = PxLength(60)
	texts := [2]string{"Item number 50", "Renamed item with a longer label"}
	edits := map[string]func(i int){
		"hover":   func(i int) { tr.SetStyle(row, [2]*Style{&normal, &hot}[i&1]) },
		"subtree": func(i int) { tr.SetStyle(row, [2]*Style{&normal, &tall}[i&1]) },
		"text":    func(i int) { tr.SetText(txt, texts[i&1]) },
	}
	// the steady state of a page that sweeps only when it must
	defer func(v bool) { fragSweepAlways = v }(fragSweepAlways)
	fragSweepAlways = false
	for _, paint := range []bool{false, true} {
		list := NewDisplayList()
		for name, edit := range edits {
			i := 0
			step := func() {
				i++
				edit(i)
				p.Layout()
				if paint {
					if err := p.Paint(list, PaintOptions{}); err != nil {
						t.Fatal(err)
					}
				}
			}
			for range 600 {
				step()
			}
			if n := testing.AllocsPerRun(50, step); n > 0 {
				t.Errorf("%s (paint %v): %v allocations per edit, want 0", name, paint, n)
			}
		}
	}
}
