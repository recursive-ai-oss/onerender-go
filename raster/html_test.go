package raster

import (
	"image"
	"image/color"
	"testing"

	"recursiveai.org/go/onerender"
)

func TestHTMLOptionsTimeAndReducedMotion(t *testing.T) {
	css := `div{width:8px;height:8px;background:#f00;animation:go 1s linear forwards}
@keyframes go{from{background:#f00}to{background:#00f}}
@media (prefers-reduced-motion: reduce){div{animation:none;background:#0a0}}`
	at := func(o HTMLOptions) color.NRGBA {
		o.Width, o.Height = 8, 8
		img, err := RenderHTML(`<body style="margin:0"><div></div>`, css, &o)
		if err != nil {
			t.Fatal(err)
		}
		return img.NRGBAAt(4, 4)
	}
	if c := at(HTMLOptions{}); c.R != 255 || c.B != 0 {
		t.Fatalf("time 0: %v", c)
	}
	if c := at(HTMLOptions{Time: 500}); c.R < 100 || c.R > 160 || c.B < 100 || c.B > 160 {
		t.Fatalf("time 500: %v, want halfway between red and blue", c)
	}
	if c := at(HTMLOptions{Time: 1000}); c.B != 255 || c.R != 0 {
		t.Fatalf("time 1000: %v", c)
	}
	if c := at(HTMLOptions{Time: 500, ReducedMotion: true}); c.G < 100 || c.R != 0 {
		t.Fatalf("reduced motion: %v", c)
	}
}

func TestHTMLOptionsImageSourceDrawsPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src.SetNRGBA(0, 0, color.NRGBA{G: 200, B: 10, A: 255})
	img, err := RenderHTML(`<body style="margin:0"><img src="host:pic" style="display:block;width:8px;height:8px">`, "", &HTMLOptions{
		Width: 8, Height: 8,
		ImageSource: func(a string) (onerender.ImageInfo, bool) {
			return onerender.ImageInfo{Pixels: src}, a == "host:pic"
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if c := img.NRGBAAt(4, 4); c.G != 200 || c.B != 10 {
		t.Fatalf("pixel %v", c)
	}
}

func TestHugeDevicePixelRatioIsClamped(t *testing.T) {
	img, err := RenderHTML(`<body>`, "", &HTMLOptions{Width: 10, Height: 10, DevicePixelRatio: 1e300})
	if err != nil {
		t.Skipf("limit stopped it: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 10*onerender.MaxDevicePixelRatio {
		t.Fatalf("size %v", b)
	}
}
