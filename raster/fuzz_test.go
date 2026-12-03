package raster_test

import (
	"math"
	"math/rand"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// randomList builds a valid display list from a seed: any list the builder
// accepts must draw without a panic and give the same pixels twice.
func randomList(seed int64) *onerender.DisplayList {
	rng := rand.New(rand.NewSource(seed))
	l := onerender.NewDisplayList()
	id := onerender.ItemID(0)
	next := func() onerender.ItemID { id++; return id }
	f := func(lim float64) float64 { return (rng.Float64()*2 - 0.5) * lim }
	col := func() onerender.Color {
		return onerender.Color{R: rng.Float32(), G: rng.Float32(), B: rng.Float32(), A: rng.Float32()}
	}
	rect := func() onerender.Rect { return onerender.Rect{X: f(60), Y: f(60), W: f(60), H: f(60)} }
	var open []func() error
	for i := 0; i < 40; i++ {
		switch rng.Intn(14) {
		case 0:
			l.FillRect(next(), rect(), onerender.SolidPaint(col()))
		case 1:
			r := onerender.Radii{}
			for k := range r {
				r[k] = rng.Float64() * 20
			}
			l.FillRoundedRect(next(), rect(), r, onerender.SolidPaint(col()))
		case 2:
			var b onerender.PathBuilder
			b.MoveTo(f(60), f(60))
			b.LineTo(f(60), f(60))
			b.QuadTo(f(60), f(60), f(60), f(60))
			b.CubicTo(f(60), f(60), f(60), f(60), f(60), f(60))
			b.Close()
			l.FillPath(next(), b.P, onerender.FillRule(rng.Intn(2)), onerender.SolidPaint(col()))
		case 3:
			s := onerender.BorderSide{Style: onerender.BorderStyle(rng.Intn(10)), Width: rng.Float64() * 6, Color: col()}
			l.DrawBorder(next(), rect(), onerender.Radii{4, 4, 4, 4, 4, 4, 4, 4}, [4]onerender.BorderSide{s, s, {Style: onerender.BorderSolid, Width: 1, Color: col()}, s})
		case 4:
			l.DrawShadow(next(), rect(), onerender.Radii{}, onerender.ShadowData{Color: col(), Offset: [2]float64{f(5), f(5)}, Blur: rng.Float64() * 12, Spread: f(4), Inset: rng.Intn(2) == 0})
		case 5:
			if p, err := l.AddGradient(onerender.Gradient{Kind: onerender.PaintKind(1 + rng.Intn(3)), From: [2]float64{f(50), f(50)}, To: [2]float64{f(50), f(50)}, Repeating: rng.Intn(2) == 0},
				[]onerender.GradientStop{{Offset: 0, Color: col()}, {Offset: rng.Float64(), Color: col()}, {Offset: 1, Color: col()}}); err == nil {
				l.FillRect(next(), rect(), p)
			}
		case 6:
			if l.PushClipRect(next(), rect()) == nil {
				open = append(open, l.PopClip)
			}
		case 7:
			if l.PushClipRoundedRect(next(), rect(), onerender.Radii{8, 8, 8, 8, 8, 8, 8, 8}) == nil {
				open = append(open, l.PopClip)
			}
		case 8:
			if l.PushTransform(next(), onerender.Matrix{math.Cos(f(3)), math.Sin(f(3)), -math.Sin(f(3)), 1 + rng.Float64(), f(20), f(20)}) == nil {
				open = append(open, l.PopTransform)
			}
		case 9:
			if l.PushGroup(next(), rng.Float64(), onerender.BlendMode(rng.Intn(17))) == nil {
				open = append(open, l.PopGroup)
			}
		case 10:
			if l.PushFilter(next(), []onerender.FilterOp{{Kind: onerender.FilterKind(rng.Intn(10)), A: rng.Float64() * 4, B: f(4), C: rng.Float64() * 3, Color: col()}}) == nil {
				open = append(open, l.PopFilter)
			}
		case 11:
			if l.PushMask(next()) == nil {
				if l.PushMaskLayer(next(), onerender.MaskMode(rng.Intn(2)), onerender.MaskComposite(rng.Intn(4))) == nil {
					l.FillRect(next(), rect(), onerender.SolidPaint(col()))
					l.PopMaskLayer()
				}
				open = append(open, l.PopMask)
			}
		case 12:
			l.DrawBackdropFilter(next(), rect(), onerender.Radii{}, []onerender.FilterOp{{Kind: onerender.FilterBlur, A: rng.Float64() * 3}})
		case 13:
			if len(open) > 0 {
				open[len(open)-1]()
				open = open[:len(open)-1]
			}
		}
	}
	for len(open) > 0 {
		open[len(open)-1]()
		open = open[:len(open)-1]
	}
	return l
}

func FuzzRender(f *testing.F) {
	for _, s := range []int64{1, 2, 3, 42, 1000} {
		f.Add(s, uint8(1))
	}
	f.Fuzz(func(t *testing.T, seed int64, dprCode uint8) {
		l := randomList(seed)
		if l.OpenDepth() != 0 {
			return
		}
		dpr := 0.5 + float64(dprCode%8)*0.5
		o := &raster.Options{DevicePixelRatio: dpr, MaxLayerPixels: 1 << 22}
		a, err := raster.Render(l, 64, 64, o)
		if err != nil {
			return
		}
		b, _ := raster.Render(l, 64, 64, o)
		for i := range a.Pix {
			if a.Pix[i] != b.Pix[i] {
				t.Fatalf("seed %d: two renders differ", seed)
			}
		}
	})
}
