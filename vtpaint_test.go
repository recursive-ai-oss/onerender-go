package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

// While a view transition runs the display list holds its pseudo-element
// tree: the old and new images of the root and of each name, blended with
// plus-lighter; afterwards the page paints itself.
func TestViewTransitionPaintsItsTree(t *testing.T) {
	doc, _ := onehtml.ParseBytes([]byte(`<style>body{margin:0}#c{position:absolute;left:0;top:0;width:100px;height:50px;background:#c33;view-transition-name:c}#c.m{left:100px}</style><div id=c></div>`))
	p := NewPage(Options{Width: 300, Height: 200})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	vt := p.StartViewTransition(func() error {
		ed := doc.Edit()
		_ = ed.SetAttribute(doc.ElementByID("c"), "class", "m")
		cs := ed.Commit()
		_, err := p.Update(cs.New, cs)
		return err
	}, ViewTransitionOptions{})
	p.SetTime(125)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	plus, fills := 0, 0
	for _, it := range l.Items() {
		if it.Kind == ItemPushGroup && it.Blend == BlendPlusLighter {
			plus++
		}
		if it.Kind == ItemFillRect {
			fills++
		}
	}
	if plus != 4 || fills < 2 {
		t.Fatalf("running: %d plus-lighter groups and %d fills, want 4 and at least 2", plus, fills)
	}
	p.SetTime(1000)
	_ = p.Paint(l, PaintOptions{})
	if vt.State() != ViewTransitionFinished {
		t.Fatalf("state %v", vt.State())
	}
	for _, it := range l.Items() {
		if it.Kind == ItemPushGroup && it.Blend == BlendPlusLighter {
			t.Fatal("a finished transition still paints its tree")
		}
	}
}
