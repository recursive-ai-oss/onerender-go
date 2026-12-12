package onerender

import (
	"runtime"
	"testing"
)

// TrimMemory changes no result: a page laid out again after it matches one
// that was never trimmed.
func TestTrimMemoryKeepsResults(t *testing.T) {
	src := scaleListHTML(200)
	a := newTestPage(t, src, 800, 600)
	b := newTestPage(t, src, 800, 600)
	b.TrimMemory()
	for _, p := range []*Page{a, b} {
		p.SetViewport(500, 600)
		p.Layout()
	}
	b.TrimMemory()
	for _, p := range []*Page{a, b} {
		p.SetViewport(800, 600)
		p.Layout()
	}
	ra, rb := a.Root(), b.Root()
	if ra.H != rb.H || len(ra.Children) != len(rb.Children) {
		t.Fatalf("trimmed page lays out to %v, untrimmed to %v", rb.H, ra.H)
	}
	da, db := NewDisplayList(), NewDisplayList()
	a.Paint(da, PaintOptions{})
	b.Paint(db, PaintOptions{})
	if da.Len() != db.Len() {
		t.Fatalf("display list of %d items after trimming, %d without", db.Len(), da.Len())
	}
}

// A row of a long list keeps a bounded number of bytes: the fragments, boxes
// and styled nodes it takes stay small because the fields few of them use sit
// in a separate part. The bound is above what is measured so that noise does
// not trip it, and well below what the rows cost with every field inline.
func TestRetainedBytesPerRow(t *testing.T) {
	const rows = 1000
	fonts := loadTestFonts(t)
	doc := parseHTML(t, scaleListHTML(rows))
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	p := NewPage(Options{Width: 800, Height: 600, Fonts: fonts})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	per := (int64(after.HeapAlloc) - int64(before.HeapAlloc)) / rows
	t.Logf("%d bytes retained per row", per)
	if per > 17500 {
		t.Errorf("%d bytes retained per row, want at most 17500", per)
	}
	runtime.KeepAlive(p)
}

// Trimming empties the shaped-run cache: the next layout shapes its text
// again, where without a trim the same texts are answered from memory.
func TestTrimMemoryEmptiesShapedRunCache(t *testing.T) {
	p := newTestPage(t, scaleListHTML(50), 800, 600)
	p.SetViewport(500, 600)
	p.Layout()
	p.SetViewport(800, 600)
	p.Layout()
	before := p.ts.shapeCalls
	p.SetViewport(500, 600)
	p.Layout()
	if p.ts.shapeCalls != before {
		t.Fatalf("an untrimmed page shaped %d texts again", p.ts.shapeCalls-before)
	}
	p.TrimMemory()
	p.SetViewport(800, 600)
	p.Layout()
	if p.ts.shapeCalls == before {
		t.Fatal("a trimmed page answered its text from the shaped-run cache")
	}
}
