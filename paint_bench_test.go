package onerender

import "testing"

// BenchmarkPaintUIPage paints the 1,000-node page into a reused list.
func BenchmarkPaintUIPage(b *testing.B) {
	p := benchPage(b, benchDoc(b, uiPageHTML(125)), 1280, 800)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil || l.Len() < 500 {
		b.Fatalf("paint: %v, %d items", err, l.Len())
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := p.Paint(l, PaintOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPatchTransform moves a transformed subtree of the page in the
// display list without relayout or allocation.
func BenchmarkPatchTransform(b *testing.B) {
	p := benchPage(b, benchDoc(b, `<style>body{margin:0}#t{transform:translate(1px,2px);width:300px}</style>`+uiPageHTML(125)+`<div id=t>`+uiPageHTML(20)+`</div>`), 1280, 800)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		b.Fatal(err)
	}
	var id ItemID
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind == ItemPushTransform {
			id = l.Item(i).ID
			break
		}
	}
	if id == 0 {
		b.Fatal("no transform item")
	}
	var d DamageRegion
	m := Matrix{1, 0, 0, 1, 1, 2}
	b.ReportAllocs()
	for b.Loop() {
		m[4]++
		d.Clear()
		if err := l.PatchTransform(id, m, &d); err != nil {
			b.Fatal(err)
		}
	}
}
