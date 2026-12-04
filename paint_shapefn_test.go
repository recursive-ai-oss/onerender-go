package onerender

import (
	"math"
	"strings"
	"testing"
)

// shapeBounds builds a shape() against a 200x100 box at the origin and
// returns the extent of its points.
func shapeBounds(t *testing.T, arg string) (minX, minY, maxX, maxY float64, ok bool) {
	t.Helper()
	var pb PathBuilder
	if !shapeFunctionPath(&pb, arg, Rect{W: 200, H: 100}) {
		return 0, 0, 0, 0, false
	}
	minX, minY, maxX, maxY, ok = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1), true
	for i := 0; i+1 < len(pb.P.Coords); i += 2 {
		minX, maxX = math.Min(minX, pb.P.Coords[i]), math.Max(maxX, pb.P.Coords[i])
		minY, maxY = math.Min(minY, pb.P.Coords[i+1]), math.Max(maxY, pb.P.Coords[i+1])
	}
	return
}

func TestShapeFunctionCommands(t *testing.T) {
	cases := []struct {
		name, arg              string
		minX, minY, maxX, maxY float64
	}{
		{"lines", "from 10px 20px, line by 100px 0px, line by 0px 50%, close", 10, 20, 110, 70},
		{"hline vline to", "from 0px 0px, hline to 50%, vline to 100%, close", 0, 0, 100, 100},
		{"position keywords", "from left top, line to right bottom", 0, 0, 200, 100},
		{"curve control points", "from 0px 0px, curve to 100px 0px with 50px 40px / 60px 40px", 0, 0, 100, 40},
		{"relative control from origin", "from 0px 50px, curve by 100px 0px with 50% 0px from origin", 0, 0, 100, 50},
		{"arc", "from 0px 50px, arc to 100px 50px of 50px cw", 0, 0, 100, 50},
	}
	for _, c := range cases {
		x0, y0, x1, y1, ok := shapeBounds(t, c.arg)
		if !ok {
			t.Errorf("%s: shape() rejected", c.name)
			continue
		}
		if !near(x0, c.minX) || !near(x1, c.maxX) || !near(y0, c.minY) || !near(y1, c.maxY) {
			t.Errorf("%s: extent = (%v %v %v %v), want (%v %v %v %v)", c.name, x0, y0, x1, y1, c.minX, c.minY, c.maxX, c.maxY)
		}
	}
	for _, bad := range []string{"", "from 0px 0px", "line to 1px 1px", "from 0px 0px, line 1px 1px", "from 0px 0px, curve to 1px 1px", "from 0px 0px, warp to 1px 1px"} {
		if _, _, _, _, ok := shapeBounds(t, bad); ok {
			t.Errorf("shape(%q) accepted", bad)
		}
	}
}

// clip-path: shape() clips like the shape it draws (CSS Shapes 2 section
// 3.4): the display list holds a clip path scope.
func TestPaintClipPathShapeFunction(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=d style="width:100px;height:100px;background:#0a0;clip-path:shape(evenodd from 10px 10px, hline by 80px, vline by 80px, hline by -80px, close, move to 30px 30px, hline by 40px, vline by 40px, hline by -40px)"></div>`)
	cp := itemsOf(p, l, "d", ItemPushClipPath)
	if len(cp) != 1 {
		t.Fatalf("clip path scopes = %d, want 1", len(cp))
	}
	if r := l.Item(cp[0]).Rule; r != FillEvenOdd {
		t.Errorf("fill rule = %v, want evenodd", r)
	}
	p, l = paintPage(t, `<body style="margin:0"><div id=d style="width:100px;height:100px;background:#0a0;clip-path:shape(from 0 0, line to nowhere)"></div>`)
	if n := len(itemsOf(p, l, "d", ItemPushClipPath)); n != 0 {
		t.Errorf("invalid shape() clipped (%d scopes)", n)
	}
}

// The margin box reaches out by the margins (CSS Masking 1 section 5.1).
func TestPaintClipPathMarginBox(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=d style="margin:20px 30px;width:100px;height:50px;background:#0a0;clip-path:inset(0) margin-box"></div>`)
	cp := itemsOf(p, l, "d", ItemPushClipRect)
	if len(cp) != 1 {
		t.Fatalf("clip scopes = %d, want 1", len(cp))
	}
	if got, want := l.Item(cp[0]).Local, (Rect{X: 0, Y: 0, W: 160, H: 90}); !rectNear(got, want) {
		t.Errorf("clip = %v, want %v", got, want)
	}
}

func TestMaskBoxKeywords(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=d style="width:100px;height:100px;padding:10px;mask-image:linear-gradient(#000,#000);mask-clip:fill-box;mask-origin:view-box"></div>`, 300, 300)
	ms := p.tree.nodes[byID(t, p, "d")].style.Paint.Masks
	if len(ms) != 1 || ms[0].Clip != AreaContent || ms[0].Origin != AreaBorder {
		t.Fatalf("mask boxes = %+v, want clip content and origin border", ms)
	}
}

// A perspective below 1px is used as 1px (CSS Transforms 2 section 13).
func TestPerspectiveBelowOnePixel(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=d style="perspective:0px"></div><div id=e style="perspective:none"></div>`, 300, 300)
	if got := p.tree.nodes[byID(t, p, "d")].style.Paint.Perspective; got != 1 {
		t.Errorf("perspective: 0px = %v, want 1", got)
	}
	if got := p.tree.nodes[byID(t, p, "e")].style.Paint.Perspective; got != 0 {
		t.Errorf("perspective: none = %v, want 0", got)
	}
}

// An SVG background with no size is drawn at the size of the area it fills,
// and each size is an image of its own.
func TestUnsizedSVGImageIsFitted(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div style="width:100px;height:60px;background:url(data:image/svg+xml,%3Csvg%20xmlns=%27http://www.w3.org/2000/svg%27%3E%3Crect%20width=%2710%27%20height=%2710%27/%3E%3C/svg%3E)"></div>`)
	n := 0
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		if it.Kind != ItemImage {
			continue
		}
		n++
		markup, ok := p.ImageSVG(l.ImageOf(i).Image)
		if !ok || !strings.Contains(string(markup), `width="100"`) || !strings.Contains(string(markup), `height="60"`) {
			t.Errorf("image markup = %q, want the 100x60 box", markup)
		}
	}
	if n != 1 {
		t.Fatalf("image items = %d, want 1", n)
	}
}

func FuzzShapeFunction(f *testing.F) {
	for _, s := range []string{
		"from 0px 0px, line to 10px 10px, close",
		"evenodd from center left, curve by 200px 0 with 50% -50% from start / 50% 0 from origin, close",
		"from 0 0, arc by 10px 10px of 5px 6px ccw large rotate 45deg, smooth to 3px 3px with 1px 1px",
		"from 0px 0px, hline by 1px, vline by 1px, smooth by 1px 1px",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 4096 {
			return
		}
		var a, b PathBuilder
		ok1 := shapeFunctionPath(&a, s, Rect{W: 120, H: 80})
		ok2 := shapeFunctionPath(&b, s, Rect{W: 120, H: 80})
		if ok1 != ok2 || (ok1 && len(a.P.Verbs) != len(b.P.Verbs)) {
			t.Fatalf("shape(%q) is not deterministic", s)
		}
		for _, v := range a.P.Coords {
			if math.IsNaN(v) {
				t.Fatalf("shape(%q) produced NaN", s)
			}
		}
	})
}
