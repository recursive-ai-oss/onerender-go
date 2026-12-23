package pdf_test

import (
	"io"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/pdf"
)

// cellList is a tagged table of rows of ten cells, each cell a tag around one
// rectangle.
func cellList(tb testing.TB, rows int) *onerender.DisplayList {
	l := onerender.NewDisplayList()
	var n uint32
	id := func() onerender.ItemID {
		n++
		return onerender.MakeItemID(n, 1, 0)
	}
	grey := onerender.SolidPaint(onerender.Color{R: 0.9, G: 0.9, B: 0.9, A: 1})
	l.BeginTag(id(), onerender.TagData{Role: onerender.TagTable, Element: "table"})
	for r := range rows {
		l.BeginTag(id(), onerender.TagData{Role: onerender.TagTR, Element: "tr"})
		for c := range 10 {
			td := onerender.TagData{Role: onerender.TagTD, Element: "td"}
			if r == 0 {
				td = onerender.TagData{Role: onerender.TagTH, Element: "th"}
			}
			l.BeginTag(id(), td)
			l.FillRect(id(), onerender.Rect{X: float64(c) * 50, Y: float64(r%50) * 18, W: 48, H: 16}, grey)
			l.EndTag()
		}
		l.EndTag()
	}
	l.EndTag()
	if err := l.Validate(); err != nil {
		tb.Fatal(err)
	}
	return l
}

func writeList(tb testing.TB, l *onerender.DisplayList) {
	w, err := pdf.NewWriter(pdf.Options{})
	if err != nil {
		tb.Fatal(err)
	}
	if err := w.AddPage(l, 800, 1000); err != nil {
		tb.Fatal(err)
	}
	if _, err := w.Finish(io.Discard); err != nil {
		tb.Fatal(err)
	}
}

// The writer and the file library under it allocate for each tagged cell; the
// bound keeps the writer from going back to a tag instance, a spare dictionary
// and a list of children for every one.
func TestTaggedCellAllocations(t *testing.T) {
	const rows, bound = 200, 16
	small, large := cellList(t, rows), cellList(t, 2*rows)
	a := testing.AllocsPerRun(3, func() { writeList(t, small) })
	b := testing.AllocsPerRun(3, func() { writeList(t, large) })
	per := (b - a) / (10 * rows)
	t.Logf("%.1f allocations for each tagged cell", per)
	if per > bound {
		t.Errorf("%.1f allocations for each tagged cell, want at most %d", per, bound)
	}
}

func BenchmarkTaggedCells(b *testing.B) {
	l := cellList(b, 1000)
	b.ReportAllocs()
	for b.Loop() {
		writeList(b, l)
	}
}
