package onerender

import "testing"

// A host with no fine pointer (any-pointer coarse or none, as on a phone) keeps
// the resize handle and a finger drags it, as Chrome for Android does.
func TestResizeHandleOnTouchHosts(t *testing.T) {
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
		want := handles(p)
		if want != 2 {
			t.Fatalf("a fine pointer draws %d handle strokes", want)
		}
		p.SetMedia(MediaFeatures{AnyPointer: k})
		p.Layout()
		if n := handles(p); n != want {
			t.Fatalf("any-pointer %q: %d handle strokes drawn, want %d", k, n, want)
		}
		r := rectOf(t, p, "b")
		x, y := r.X+r.W-4, r.Y+r.H-4
		if !p.IsOverResizeHandle(x, y) {
			t.Fatal("corner is no handle on a touch host")
		}
		p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y, PointerType: PointerTouch})
		p.Pointer(PointerInput{Action: PointerMove, X: x + 30, Y: y + 20, PointerType: PointerTouch})
		p.Pointer(PointerInput{Action: PointerUp, X: x + 30, Y: y + 20, PointerType: PointerTouch})
		if g := rectOf(t, p, "b"); g.W != r.W+30 || g.H != r.H+20 {
			t.Fatalf("a finger drag gave %v from %v", g, r)
		}
	}
}
