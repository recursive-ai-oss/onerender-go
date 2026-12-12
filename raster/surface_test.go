package raster_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"sync"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// A page with text, a gradient, a border and a shadow, painted once.
func pageList(t testing.TB) *onerender.DisplayList {
	t.Helper()
	p := onerender.NewPage(onerender.Options{Width: 120, Height: 90, Fonts: onerender.NewRegisteredFonts()})
	doc, err := onehtml.ParseBytes([]byte(`<body style="margin:6px"><div style="padding:8px;border:3px solid #369;border-radius:8px;
		background:linear-gradient(#fd8,#f80);box-shadow:3px 3px 6px #0008">Hello <b>wide</b> world, wrapped text</div>`))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	return l
}

func TestDrawAcceptsOtherSurfaces(t *testing.T) {
	l := pageList(t)
	want, err := raster.Render(l, 120, 90, raster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// An *image.RGBA surface gets the same pixels (the page is opaque).
	rgba := image.NewRGBA(image.Rect(0, 0, 120, 90))
	for i := range rgba.Pix {
		rgba.Pix[i] = 0xff
	}
	if err := raster.Draw(rgba, l, raster.Options{}); err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 90; y++ {
		for x := 0; x < 120; x++ {
			w := want.NRGBAAt(x, y)
			if g := rgba.RGBAAt(x, y); g != color.RGBA(w) {
				t.Fatalf("RGBA pixel (%d,%d) = %v, want %v", x, y, g, w)
			}
		}
	}
	// DrawRegion on it touches nothing outside the region.
	rgba2 := image.NewRGBA(image.Rect(0, 0, 120, 90))
	if err := raster.DrawRegion(rgba2, image.Rect(10, 10, 40, 40), l, raster.Options{}); err != nil {
		t.Fatal(err)
	}
	if rgba2.RGBAAt(5, 5) != (color.RGBA{}) || rgba2.RGBAAt(20, 20) == (color.RGBA{}) {
		t.Errorf("region draw: outside %v, inside %v", rgba2.RGBAAt(5, 5), rgba2.RGBAAt(20, 20))
	}
}

func TestDrawRefusesBadSurfaces(t *testing.T) {
	l := onerender.NewDisplayList()
	sub := image.NewNRGBA(image.Rect(0, 0, 20, 20)).SubImage(image.Rect(5, 5, 15, 15)).(*image.NRGBA)
	if err := raster.Draw(sub, l, raster.Options{}); !errors.Is(err, onerender.ErrInvalidArgument) {
		t.Errorf("NRGBA sub-image: %v, want ErrInvalidArgument", err)
	}
	if err := raster.Draw(image.NewRGBA(image.Rect(2, 2, 10, 10)), l, raster.Options{}); !errors.Is(err, onerender.ErrInvalidArgument) {
		t.Errorf("RGBA away from the origin: %v, want ErrInvalidArgument", err)
	}
	if err := raster.Draw(nil, l, raster.Options{}); !errors.Is(err, onerender.ErrInvalidArgument) {
		t.Errorf("nil surface: %v", err)
	}
	var typedNil *image.NRGBA
	if err := raster.DrawRegion(typedNil, image.Rect(0, 0, 1, 1), l, raster.Options{}); !errors.Is(err, onerender.ErrInvalidArgument) {
		t.Errorf("nil *NRGBA: %v", err)
	}
}

func TestOptionsSize(t *testing.T) {
	for _, c := range []struct {
		dpr, w, h float64
		ww, hh    int
	}{
		{0, 100, 50, 100, 50},
		{2, 100.2, 50, 201, 100},
		{1.5, 10, 3, 15, 5},
		{1, -4, 0, 0, 0},
		{1, 1e12, 5, raster.MaxDimension + 1, 5},
	} {
		w, h := raster.Options{DevicePixelRatio: c.dpr}.Size(c.w, c.h)
		if w != c.ww || h != c.hh {
			t.Errorf("Size(dpr %v, %v, %v) = %d, %d; want %d, %d", c.dpr, c.w, c.h, w, h, c.ww, c.hh)
		}
	}
}

// Renders from one unchanged list on different surfaces may run at once; run
// with -race. Every result equals the serial render.
func TestConcurrentRenders(t *testing.T) {
	l := pageList(t)
	want, err := raster.Render(l, 120, 90, raster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 24)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 3; i++ {
				switch g % 3 {
				case 0:
					img, err := raster.Render(l, 120, 90, raster.Options{})
					if err != nil || !bytes.Equal(img.Pix, want.Pix) {
						errs <- errors.New("Render differs")
					}
				case 1:
					img := image.NewNRGBA(image.Rect(0, 0, 120, 90))
					for k := range img.Pix {
						img.Pix[k] = 0xff
					}
					if err := raster.Draw(img, l, raster.Options{}); err != nil || !bytes.Equal(img.Pix, want.Pix) {
						errs <- errors.New("Draw differs")
					}
				default:
					img := image.NewNRGBA(image.Rect(0, 0, 120, 90))
					if err := raster.DrawRegion(img, image.Rect(0, 0, 120, 90), l, raster.Options{}); err != nil || !bytes.Equal(img.Pix, want.Pix) {
						errs <- errors.New("DrawRegion differs")
					}
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// A region drawn on a surface that is not an *image.NRGBA gives the pixels of
// a full render, touches nothing else, and costs what the region costs: the
// canvas is the region's size, not the surface's.
func TestDrawRegionOtherSurfaceUsesRegionCanvas(t *testing.T) {
	for _, l := range []*onerender.DisplayList{complexList(), pageList(t)} {
		checkRegionOnRGBA(t, l)
	}
	l := pageList(t)
	big := image.NewRGBA(image.Rect(0, 0, 2000, 2000))
	small := image.Rect(10, 10, 30, 30)
	allocs := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := raster.DrawRegion(big, small, l, raster.Options{}); err != nil {
				b.Fatal(err)
			}
		}
	})
	if got := allocs.AllocedBytesPerOp(); got > 1<<20 {
		t.Fatalf("a 20 x 20 region on a 2000 x 2000 surface allocated %d bytes per draw", got)
	}
}

func checkRegionOnRGBA(t *testing.T, l *onerender.DisplayList) {
	t.Helper()
	full, err := raster.Render(l, 80, 80, raster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, rg := range []image.Rectangle{image.Rect(10, 5, 50, 45), image.Rect(35, 35, 70, 70), image.Rect(-5, -5, 3, 3), image.Rect(0, 0, 80, 80)} {
		img := image.NewRGBA(image.Rect(0, 0, 80, 80))
		for i := range img.Pix {
			img.Pix[i] = 0xff
		}
		if err := raster.DrawRegion(img, rg, l, raster.Options{}); err != nil {
			t.Fatal(err)
		}
		in := rg.Intersect(img.Bounds())
		for y := 0; y < 80; y++ {
			for x := 0; x < 80; x++ {
				got := img.RGBAAt(x, y)
				if image.Pt(x, y).In(in) {
					if w := color.RGBA(full.NRGBAAt(x, y)); got != w {
						t.Fatalf("region %v pixel (%d,%d) = %v, full render has %v", rg, x, y, got, w)
					}
				} else if got != (color.RGBA{255, 255, 255, 255}) {
					t.Fatalf("region %v touched (%d,%d)", rg, x, y)
				}
			}
		}
	}
}
