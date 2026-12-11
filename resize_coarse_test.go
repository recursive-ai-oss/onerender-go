package onerender

import "testing"

// With no fine pointer (any-pointer coarse or none) a box draws no resize
// handle and a press in its corner starts no drag; the computed resize stays
// as written and a fine pointer brings the handle back.
func TestResizeHandleNeedsFinePointer(t *testing.T) {
	const page = `<style>body{margin:0}#b{width:100px;height:60px;overflow:auto;resize:both;position:absolute;left:10px;top:10px;box-sizing:border-box}</style><div id=b>text</div>`
	handles := func(p *Page) int {
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, it := range l.Items() {
			if it.Kind == ItemFillPath && it.Paint.Color == rgb8(102, 102, 102) {
				n++
			}
		}
		return n
	}
	for _, k := range []PointerKind{PointerCoarse, PointerNone} {
		p := newTestPage(t, page, 300, 200)
		if handles(p) != 2 {
			t.Fatal("a fine pointer draws no handle")
		}
		p.SetMedia(MediaFeatures{AnyPointer: k})
		p.Layout()
		if n := handles(p); n != 0 {
			t.Fatalf("any-pointer %q: %d handle strokes drawn", k, n)
		}
		r := rectOf(t, p, "b")
		x, y := r.X+r.W-4, r.Y+r.H-4
		if p.IsOverResizeHandle(x, y) {
			t.Fatal("corner is a handle without a fine pointer")
		}
		p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
		p.Pointer(PointerInput{Action: PointerMove, X: x + 30, Y: y + 20})
		p.Pointer(PointerInput{Action: PointerUp, X: x + 30, Y: y + 20})
		if g := rectOf(t, p, "b"); g != r {
			t.Fatalf("a corner press resized the box to %v", g)
		}
		if v, _ := p.computedValue(byID(t, p, "b"), "", "resize"); v != "both" {
			t.Fatalf("computed resize = %q", v)
		}
		p.SetMedia(MediaFeatures{})
		p.Layout()
		if handles(p) != 2 || !p.IsOverResizeHandle(x, y) {
			t.Fatal("the handle did not come back with a fine pointer")
		}
	}
}
