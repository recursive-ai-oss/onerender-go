package onerender

import "testing"

const resizeHostPage = `<style>body{margin:0}#b{width:100px;height:60px;overflow:auto;resize:both;position:absolute;left:10px;top:10px;box-sizing:border-box}</style><div id=b>text</div>`

// resizeStrokes returns the filled paths of the handle of #b: those painted in
// the dark and in the light colour of the light scheme.
func resizeStrokes(t *testing.T, p *Page) (dark, light []Rect) {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, it := range l.Items() {
		if it.Kind != ItemFillPath {
			continue
		}
		switch it.Paint.Color {
		case rgb8(102, 102, 102):
			dark = append(dark, it.Rect)
		case rgb8(255, 255, 255):
			light = append(light, it.Rect)
		}
	}
	return dark, light
}

// A host on a platform that shows no resize handle turns them off: nothing is
// drawn and a press in the corner starts no drag.
func TestNoResizeHandlesOption(t *testing.T) {
	p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t), NoResizeHandles: true})
	if err := p.LoadDocument(parseHTML(t, resizeHostPage)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if d, l := resizeStrokes(t, p); len(d)+len(l) != 0 {
		t.Fatalf("handles drawn with NoResizeHandles: %d dark, %d light", len(d), len(l))
	}
	r := rectOf(t, p, "b")
	x, y := r.X+r.W-4, r.Y+r.H-4
	if p.IsOverResizeHandle(x, y) {
		t.Error("the corner is a handle with NoResizeHandles")
	}
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerMove, X: x + 30, Y: y + 20})
	p.Pointer(PointerInput{Action: PointerUp, X: x + 30, Y: y + 20})
	p.Layout()
	if got := rectOf(t, p, "b"); got != r {
		t.Errorf("a drag resized the box: %v, was %v", got, r)
	}
	on := newTestPage(t, resizeHostPage, 300, 200)
	if d, _ := resizeStrokes(t, on); len(d) != 2 {
		t.Errorf("default page draws %d dark strokes, want 2", len(d))
	}
}

// A host with no fine pointer draws the small phone mark: two dark strokes
// and two single light pixels, a few device pixels across at every device
// pixel ratio, instead of the desktop glyph.
func TestTouchResizeMark(t *testing.T) {
	for _, dpr := range []float64{1, 2, 2.625} {
		desk := NewPage(Options{Width: 300, Height: 200, DevicePixelRatio: dpr, Fonts: loadTestFonts(t)})
		touch := NewPage(Options{Width: 300, Height: 200, DevicePixelRatio: dpr, Fonts: loadTestFonts(t), Media: &MediaFeatures{AnyPointer: PointerCoarse}})
		for _, p := range []*Page{desk, touch} {
			if err := p.LoadDocument(parseHTML(t, resizeHostPage)); err != nil {
				t.Fatal(err)
			}
			p.Layout()
		}
		dd, _ := resizeStrokes(t, desk)
		td, tl := resizeStrokes(t, touch)
		if len(dd) != 2 || len(td) != 2 || len(tl) != 2 {
			t.Fatalf("dpr %v: strokes desktop %d, touch %d dark %d light; want 2, 2 and 2", dpr, len(dd), len(td), len(tl))
		}
		for _, r := range td {
			if r.W > 5/dpr+1e-9 || r.H > 5/dpr+1e-9 {
				t.Errorf("dpr %v: a touch stroke spans %.3f x %.3f css px, more than 5 device pixels", dpr, r.W, r.H)
			}
		}
		for _, r := range tl {
			if d := r.W - 1/dpr; d > 1e-9 || d < -1e-9 {
				t.Errorf("dpr %v: a light pixel is %.3f css px wide, want one device pixel", dpr, r.W)
			}
		}
		if td[0].W >= dd[0].W {
			t.Errorf("dpr %v: touch mark %v is not smaller than the desktop one %v", dpr, td[0], dd[0])
		}
	}
}

// Layout never depends on the pointer or hover features of the host: only
// paint does.
func TestLayoutIgnoresPointerFeatures(t *testing.T) {
	const page = `<style>body{margin:0}</style><input value=a><input type=checkbox><input type=range><input type=time><input type=color><select><option>x</option></select><textarea></textarea><button>b</button><div style="width:80px;height:40px;overflow:auto;resize:both">z</div>`
	base := newTestPage(t, page, 400, 300)
	want := dumpGeometry(base)
	for _, m := range []MediaFeatures{{AnyPointer: PointerCoarse}, {Pointer: PointerCoarse, AnyPointer: PointerCoarse}, {AnyPointer: PointerNone, NoHover: true}} {
		p := newTestPage(t, page, 400, 300)
		p.SetMedia(m)
		p.Layout()
		if got := dumpGeometry(p); got != want {
			t.Errorf("media %+v changed the layout:\n%s", m, firstDiff(want, got))
		}
	}
}
