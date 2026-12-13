package onerender

import "testing"

// A text edit in a page in standards mode is laid out on its own block (see
// the outer-size layout), and repeated edits take back the fragments and child
// lists of the layout they replace, with and without a paint into a reused
// display list: a few allocations remain (the child lists of lines come from
// the heap now and then), where each edit used to make sixteen.
func TestAloneLayoutEditsReuseMemory(t *testing.T) {
	if raceEnabled {
		t.Skip("allocation counts are not stable under the race detector")
	}
	p := newTestPage(t, "<!doctype html>"+uiPageHTML(125), 1000, 700)
	tr := p.Tree()
	row := byID(t, p, "r50")
	txt := tr.FirstChild(tr.FirstChild(row))
	texts := [2]string{"Item number 50", "Renamed item with a longer label"}
	defer func(v bool) { fragSweepAlways = v }(fragSweepAlways)
	fragSweepAlways = false
	for _, paint := range []bool{false, true} {
		list := NewDisplayList()
		i := 0
		step := func() {
			i++
			tr.SetText(txt, texts[i&1])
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
		w := p.contained
		if n := testing.AllocsPerRun(50, step); n > 4 {
			t.Errorf("paint %v: %v allocations per edit, want at most 4", paint, n)
		}
		if p.contained == w {
			t.Errorf("paint %v: the edits were not laid out on their own block", paint)
		}
	}
}
