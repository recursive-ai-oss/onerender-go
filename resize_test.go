package onerender

import (
	"math"
	"testing"
)

func layerDrag(p *Page, x0, y0, x1, y1 float64) {
	p.Pointer(PointerInput{Action: PointerMove, X: x0, Y: y0})
	p.Pointer(PointerInput{Action: PointerDown, X: x0, Y: y0})
	p.Pointer(PointerInput{Action: PointerMove, X: (x0 + x1) / 2, Y: (y0 + y1) / 2})
	p.Pointer(PointerInput{Action: PointerMove, X: x1, Y: y1})
	p.Pointer(PointerInput{Action: PointerUp, X: x1, Y: y1})
}

// Dragging the handle of a box with resize sets its size; the page fires no
// pointer event for the drag.
func TestResizeHandleDragsSize(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}#b{width:100px;height:60px;overflow:auto;resize:both;border:2px solid #000;padding:3px;position:absolute;left:10px;top:10px}</style><div id=b>text</div>`, 400, 300)
	b := byID(t, p, "b")
	before := rectOf(t, p, "b") // 10,10 110x70 (content-box sizing)
	// the handle sits at the padding box corner: 15 px square
	if !p.IsOverResizeHandle(before.X+before.W-4, before.Y+before.H-4) || p.IsOverResizeHandle(before.X+10, before.Y+10) {
		t.Fatal("IsOverResizeHandle disagrees with the corner square")
	}
	if c, _ := p.CursorAt(before.X+before.W-4, before.Y+before.H-4); c.Kind != "se-resize" {
		t.Fatalf("cursor over the handle = %q", c.Kind)
	}
	var events int
	for _, typ := range []string{"pointerdown", "pointermove", "mousedown", "mouseup", "click"} {
		p.AddEventListener(NodeDocument, typ, func(e *Event) { events++ }, ListenerOptions{Capture: true})
	}
	x0, y0 := before.X+before.W-4, before.Y+before.H-4
	p.Pointer(PointerInput{Action: PointerDown, X: x0, Y: y0})
	p.Pointer(PointerInput{Action: PointerMove, X: x0 + 20, Y: y0 + 8})
	p.Pointer(PointerInput{Action: PointerMove, X: x0 + 40, Y: y0 + 20})
	p.Pointer(PointerInput{Action: PointerUp, X: x0 + 40, Y: y0 + 20})
	if events != 0 {
		t.Fatalf("%d pointer events reached the page during a handle drag", events)
	}
	got := rectOf(t, p, "b")
	if !near(got.W, before.W+40) || !near(got.H, before.H+20) || got.X != before.X || got.Y != before.Y {
		t.Fatalf("after drag %v, want %vx%v at the same corner", got, before.W+40, before.H+20)
	}
	// the same page built with that size is what the drag made (incremental = fresh)
	fresh := newTestPage(t, `<style>body{margin:0}#b{width:140px;height:80px;overflow:auto;resize:both;border:2px solid #000;padding:3px;position:absolute;left:10px;top:10px}</style><div id=b>text</div>`, 400, 300)
	if fr := rectOf(t, fresh, "b"); fr != got {
		t.Fatalf("fresh %v != dragged %v", fr, got)
	}
	_ = b
	// a box never shrinks below the handle
	r := rectOf(t, p, "b")
	layerDrag(p, r.X+r.W-4, r.Y+r.H-4, r.X-500, r.Y-500)
	if g := rectOf(t, p, "b"); g.W < 15 || g.H < 15 || g.W > 16 {
		t.Fatalf("shrunk to %v, want the 15 px minimum", g)
	}
}

func TestResizeAxesAndNone(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}div,textarea{position:absolute;left:10px;width:100px;height:50px;overflow:hidden;margin:0;box-sizing:border-box}
#h{top:0;resize:horizontal}#v{top:80px;resize:vertical}#n{top:160px;resize:none}#vis{top:240px;overflow:visible;resize:both}textarea{top:300px}</style>
<div id=h></div><div id=v></div><div id=n></div><div id=vis></div><textarea id=ta></textarea>`, 400, 400)
	layerDrag(p, 108, 48, 148, 78)
	if r := rectOf(t, p, "h"); !near(r.W, 140) || !near(r.H, 50) {
		t.Fatalf("horizontal: %v", r)
	}
	layerDrag(p, 108, 128, 148, 158)
	if r := rectOf(t, p, "v"); !near(r.W, 100) || !near(r.H, 80) {
		t.Fatalf("vertical: %v", r)
	}
	if p.IsOverResizeHandle(108, 208) || p.IsOverResizeHandle(108, 288) {
		t.Fatal("resize none or visible overflow has a handle")
	}
	r0 := rectOf(t, p, "ta")
	if !p.IsOverResizeHandle(r0.X+r0.W-4, r0.Y+r0.H-4) {
		t.Fatal("a textarea has no handle")
	}
	layerDrag(p, r0.X+r0.W-4, r0.Y+r0.H-4, r0.X+r0.W+16, r0.Y+r0.H+16)
	if r := rectOf(t, p, "ta"); !near(r.W, r0.W+20) || !near(r.H, r0.H+20) {
		t.Fatalf("textarea: %v from %v", r, r0)
	}
}

// A right-to-left box has its handle at the bottom left, and dragging left
// widens it.
func TestResizeRightToLeftMirrors(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}#b{position:absolute;left:100px;top:10px;width:100px;height:50px;overflow:auto;resize:both;direction:rtl;margin:0;box-sizing:border-box}</style><div id=b></div>`, 400, 300)
	r := rectOf(t, p, "b")
	if p.IsOverResizeHandle(r.X+r.W-4, r.Y+r.H-4) || !p.IsOverResizeHandle(r.X+4, r.Y+r.H-4) {
		t.Fatal("the handle is not at the bottom left")
	}
	if c, _ := p.CursorAt(r.X+4, r.Y+r.H-4); c.Kind != "sw-resize" {
		t.Fatalf("cursor = %q", c.Kind)
	}
	layerDrag(p, r.X+4, r.Y+r.H-4, r.X-26, r.Y+r.H+6)
	if g := rectOf(t, p, "b"); !near(g.W, 130) || !near(g.H, 60) {
		t.Fatalf("after a leftward drag %v, want 130x60", g)
	}
}

// The handle is drawn above the content, in the padding box corner.
func TestResizeHandlePaints(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}#b{width:60px;height:40px;overflow:hidden;resize:both;background:#fff}</style><div id=b></div>`, 100, 100)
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
	if n != 2 {
		t.Fatalf("%d dark handle strokes, want 2", n)
	}
}

// A box at a fractional offset draws its handle on the same whole pixels
// as the box edges, so the strokes stay crisp.
func TestResizeHandleSnapsToDevicePixels(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}#b{margin-top:10.4px;width:60px;height:40.3px;overflow:hidden;resize:both;background:#fff}</style><div id=b></div>`, 100, 100)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	n := 0
	for i, it := range l.Items() {
		if it.Kind != ItemFillPath || it.Paint.Color != rgb8(102, 102, 102) {
			continue
		}
		n++
		// A stroke is a quad around a line between pixel centres, so the
		// mean of its corners sits on a half pixel when the box edge is whole.
		c := l.PathOf(i).Coords
		my := (c[1] + c[3] + c[5] + c[7]) / 4
		if f := my - math.Floor(my); math.Abs(f-0.5) > 1e-9 {
			t.Fatalf("stroke centre y %v is off the pixel grid", my)
		}
	}
	if n != 2 {
		t.Fatalf("%d strokes", n)
	}
}

func darkHandleStrokes(t *testing.T, html string) (n, last int) {
	t.Helper()
	p := newTestPage(t, html, 300, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i, it := range l.Items() {
		if it.Kind == ItemFillPath && it.Paint.Color == rgb8(102, 102, 102) {
			n, last = n+1, i
		}
	}
	if n > 0 && last < l.Len()-1 {
		// nothing but pops may follow the handle
		for _, it := range l.Items()[last+1:] {
			if it.Kind == ItemFillRect || it.Kind == ItemFillRoundedRect || it.Kind == ItemFillPath {
				t.Fatalf("%v item paints after the handle", it.Kind)
			}
		}
	}
	return n, last
}

// A stacking context inside the box does not hide the handle.
func TestResizeHandleAboveStackingChild(t *testing.T) {
	n, _ := darkHandleStrokes(t, `<style>body{margin:0}</style><div style="width:200px;height:200px;overflow:auto;resize:both"><div style="width:100%;height:100%;background:#ff0;will-change:transform"></div></div>`)
	if n != 2 {
		t.Fatalf("%d dark strokes, want 2", n)
	}
}

// A textarea with the basic appearance draws no native handle.
func TestResizeHandleBasicAppearance(t *testing.T) {
	if n, _ := darkHandleStrokes(t, `<textarea style="width:150px;height:40px">v</textarea>`); n != 2 {
		t.Fatalf("native textarea: %d strokes, want 2", n)
	}
	if n, _ := darkHandleStrokes(t, `<textarea style="appearance:base;width:150px;height:40px">v</textarea>`); n != 0 {
		t.Fatalf("basic textarea: %d strokes, want 0", n)
	}
}

// A touch contact grabs the handle from a 31 px square in the corner, where a
// mouse needs the 15 px one; the drag follows the finger and no page event or
// scroll comes of it.
func TestResizeHandleTouchGrab(t *testing.T) {
	const page = `<style>body{margin:0}#b{width:200px;height:200px;overflow:auto;resize:both;position:absolute;left:10px;top:10px;box-sizing:border-box}</style><div id=b><div style="height:900px">tall</div></div>`
	p := newTestPage(t, page, 400, 300)
	r := rectOf(t, p, "b")
	var events int
	for _, typ := range []string{"pointerdown", "pointermove", "pointerup", "touchstart", "mousedown", "click"} {
		p.AddEventListener(NodeDocument, typ, func(e *Event) { events++ }, ListenerOptions{Capture: true})
	}
	x0, y0 := r.X+r.W-25, r.Y+r.H-25 // inside 31, outside 15
	if p.IsOverResizeHandle(x0, y0) {
		t.Fatal("a mouse reached the handle from 25 px away")
	}
	// A mouse press there is not a drag.
	p.Pointer(PointerInput{Action: PointerDown, X: x0, Y: y0})
	p.Pointer(PointerInput{Action: PointerUp, X: x0, Y: y0})
	if g := rectOf(t, p, "b"); g != r {
		t.Fatalf("a mouse press at 25 px resized the box to %v", g)
	}
	events = 0
	touch := func(a PointerAction, x, y float64) {
		p.Pointer(PointerInput{Action: a, X: x, Y: y, PointerType: PointerTouch})
	}
	touch(PointerDown, x0, y0)
	touch(PointerMove, x0+10, y0+5)
	touch(PointerMove, x0+30, y0+20)
	touch(PointerUp, x0+30, y0+20)
	if got := rectOf(t, p, "b"); !near(got.W, r.W+30) || !near(got.H, r.H+20) {
		t.Fatalf("touch drag gave %v, want %vx%v", got, r.W+30, r.H+20)
	}
	if events != 0 {
		t.Fatalf("%d pointer events reached the page", events)
	}
	if _, y := p.ScrollOffset(byID(t, p, "b")); y != 0 {
		t.Fatalf("the drag scrolled the box to %v", y)
	}
	// Outside the 31 px square a touch is an ordinary touch.
	r = rectOf(t, p, "b")
	touch(PointerDown, r.X+r.W-40, r.Y+r.H-40)
	touch(PointerUp, r.X+r.W-40, r.Y+r.H-40)
	if g := rectOf(t, p, "b"); g != r {
		t.Fatalf("a touch 40 px away resized the box to %v", g)
	}
}
