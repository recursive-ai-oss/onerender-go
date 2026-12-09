package render

import (
	"image"
	"image/color"
	"testing"

	"recursiveai.org/go/onerender"
)

func TestOptionsTimeAndReducedMotion(t *testing.T) {
	css := `div{width:8px;height:8px;background:#f00;animation:go 1s linear forwards}
@keyframes go{from{background:#f00}to{background:#00f}}
@media (prefers-reduced-motion: reduce){div{animation:none;background:#0a0}}`
	at := func(o Options) color.NRGBA {
		o.Width, o.Height = 8, 8
		img, err := HTML(`<body style="margin:0"><div></div>`, css, o)
		if err != nil {
			t.Fatal(err)
		}
		return img.NRGBAAt(4, 4)
	}
	if c := at(Options{}); c.R != 255 || c.B != 0 {
		t.Fatalf("time 0: %v", c)
	}
	if c := at(Options{Time: 500}); c.R < 100 || c.R > 160 || c.B < 100 || c.B > 160 {
		t.Fatalf("time 500: %v, want halfway between red and blue", c)
	}
	if c := at(Options{Time: 1000}); c.B != 255 || c.R != 0 {
		t.Fatalf("time 1000: %v", c)
	}
	if c := at(Options{Time: 500, ReducedMotion: true}); c.G < 100 || c.R != 0 {
		t.Fatalf("reduced motion: %v", c)
	}
}

func TestOptionsImageSourceDrawsPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src.SetNRGBA(0, 0, color.NRGBA{G: 200, B: 10, A: 255})
	img, err := HTML(`<body style="margin:0"><img src="host:pic" style="display:block;width:8px;height:8px">`, "", Options{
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
	img, err := HTML(`<body>`, "", Options{Width: 10, Height: 10, DevicePixelRatio: 1e300})
	if err != nil {
		t.Skipf("limit stopped it: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 10*onerender.MaxDevicePixelRatio {
		t.Fatalf("size %v", b)
	}
}

func TestDiagnoseHearsAboutMissingResources(t *testing.T) {
	var got []onerender.Diagnostic
	_, err := HTML(`<img src="gone.png" width=4 height=4><p>text</p>`, "", Options{
		Width: 20, Height: 20,
		Diagnose: func(d onerender.Diagnostic) { got = append(got, d) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Kind != onerender.DiagMissingResource {
		t.Fatalf("diagnostics %v: want one missing resource", got)
	}
}

// The text of an inline SVG is drawn with the page's fonts.
func TestInlineSVGTextIsDrawn(t *testing.T) {
	img, err := HTML(`<body style="margin:0"><svg width="120" height="40"><text x="4" y="30" font-size="28" fill="#000">Hi</text></svg>`, "", Options{Width: 120, Height: 40})
	if err != nil {
		t.Fatal(err)
	}
	dark := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := img.NRGBAAt(x, y); c.R < 100 && c.A > 200 {
				dark++
			}
		}
	}
	if dark < 40 {
		t.Errorf("%d dark pixels, want the glyphs drawn", dark)
	}
}

// In vertical text text-underline-position left and right put the underline
// at that edge of the text, outside it, and an overline takes the other edge
// (CSS Text Decoration 4 section 2.7).
func TestVerticalUnderlineSide(t *testing.T) {
	cols := func(style string) (lo, hi int) {
		html := `<body style="margin:0"><div style="margin:20px;writing-mode:vertical-lr;font:20px/1 'Liberation Serif';color:transparent;text-decoration-color:#0a0;text-decoration-skip-ink:none;text-decoration-thickness:2px;` + style + `">XXXX</div>`
		img, err := HTML(html, "", Options{Width: 80, Height: 160})
		if err != nil {
			t.Fatal(err)
		}
		lo, hi = 1<<30, -1
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if c := img.NRGBAAt(x, y); c.G > 100 && c.R < 100 {
					lo, hi = min(lo, x), max(hi, x)
				}
			}
		}
		return lo, hi
	}
	// The text occupies x 20 to 40.
	if lo, _ := cols("text-decoration-line:underline;text-underline-position:right"); lo < 40 {
		t.Errorf("underline at right starts at x=%d, want it at or past the text's right edge 40", lo)
	}
	if _, hi := cols("text-decoration-line:underline;text-underline-position:left"); hi >= 20 {
		t.Errorf("underline at left ends at x=%d, want it before the text's left edge 20", hi)
	}
	if _, hi := cols("text-decoration-line:overline;text-underline-position:right"); hi >= 20 {
		t.Errorf("overline with the underline at right ends at x=%d, want it on the left, before 20", hi)
	}
	if lo, _ := cols("text-decoration-line:underline;text-underline-position:right;text-underline-offset:30px"); lo < 70 {
		t.Errorf("underline at right with offset 30px starts at x=%d, want at least 70", lo)
	}
}
