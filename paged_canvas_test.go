package onerender

import "testing"

// A background the body propagates to the canvas fills the page area even
// when the document has no content to fill it.
func TestPagedCanvasFillsPageAreaOfEmptyDocument(t *testing.T) {
	_, d := paginate(t, `<!DOCTYPE html><style>@page{size:100px 80px;margin:10px}body{background:blue}</style>`, PagedOptions{})
	l := NewDisplayList()
	if err := d.PaintPage(l, 0, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, it := range l.Items() {
		if it.Kind == ItemFillRect && it.Paint.Color.B == 1 && it.Rect == (Rect{10, 10, 80, 60}) {
			return
		}
	}
	t.Fatalf("no blue fill over the page area in %d items", l.Len())
}
