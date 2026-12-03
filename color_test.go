package onerender

import (
	"image/color"
	"math"
	"testing"
)

func TestColorIsAColor(t *testing.T) {
	var _ color.Color = Color{}
	r, g, b, a := Color{R: 1, G: 0.5, B: 0, A: 1}.RGBA()
	if r != 0xffff || g != 0x8000 || b != 0 || a != 0xffff {
		t.Errorf("opaque: %x %x %x %x", r, g, b, a)
	}
	// Premultiplied: half-covered red.
	r, g, b, a = Color{R: 1, A: 0.5}.RGBA()
	if r != 0x8000 || g != 0 || b != 0 || a != 0x8000 {
		t.Errorf("half alpha: %x %x %x %x", r, g, b, a)
	}
	r, g, b, a = Color{R: float32(math.NaN()), G: -3, B: 7, A: 2}.RGBA()
	if r != 0 || g != 0 || b != 0xffff || a != 0xffff {
		t.Errorf("out of range: %x %x %x %x", r, g, b, a)
	}
}

func TestColorFromRoundTrips(t *testing.T) {
	for _, c := range []color.NRGBA{{255, 0, 0, 255}, {10, 200, 30, 255}, {0, 0, 0, 0}, {255, 128, 0, 128}} {
		got := ColorFrom(c)
		back := color.NRGBAModel.Convert(got).(color.NRGBA)
		if d := absDiff(back.R, c.R) + absDiff(back.G, c.G) + absDiff(back.B, c.B) + absDiff(back.A, c.A); d > 2 {
			t.Errorf("%v -> %v -> %v", c, got, back)
		}
	}
	if ColorFrom(nil) != (Color{}) || ColorFrom(color.Transparent) != (Color{}) {
		t.Error("nil and transparent are zero")
	}
	if c := ColorFrom(color.RGBA{R: 0x80, A: 0xff}); math.Abs(float64(c.R)-128.0/255) > 1e-6 || c.A != 1 {
		t.Errorf("premultiplied opaque: %v", c)
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestDamageRectangle(t *testing.T) {
	var d DamageRegion
	if !d.Rectangle(2).Empty() {
		t.Error("no damage is an empty rectangle")
	}
	d.Add(Rect{X: 1.2, Y: 2.5, W: 3, H: 1})
	r := d.Rectangle(2)
	if r.Min.X != 2 || r.Min.Y != 5 || r.Max.X != 9 || r.Max.Y != 7 {
		t.Errorf("rectangle %v", r)
	}
	if d.Rectangle(0) != d.Rectangle(1) {
		t.Error("dpr 0 counts as 1")
	}
}
