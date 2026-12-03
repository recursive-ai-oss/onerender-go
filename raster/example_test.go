package raster_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// A display list drawn into pixels: a red square on white.
func ExampleRender() {
	l := onerender.NewDisplayList()
	l.FillRect(1, onerender.Rect{X: 1, Y: 1, W: 2, H: 2}, onerender.SolidPaint(onerender.Color{R: 1, A: 1}))
	img, err := raster.Render(l, 4, 4, nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(img.NRGBAAt(0, 0), img.NRGBAAt(1, 1))
	// Output: {255 255 255 255} {255 0 0 255}
}

// DrawRegion redraws only the damaged rectangle of an existing image.
func ExampleDrawRegion() {
	l := onerender.NewDisplayList()
	l.FillRect(1, onerender.Rect{W: 4, H: 4}, onerender.SolidPaint(onerender.Color{B: 1, A: 1}))
	img, _ := raster.Render(onerender.NewDisplayList(), 4, 4, &raster.Options{Background: color.Black})
	_ = raster.DrawRegion(img, image.Rect(2, 2, 4, 4), l, nil)
	fmt.Println(img.NRGBAAt(0, 0), img.NRGBAAt(2, 2))
	// Output: {0 0 0 255} {0 0 255 255}
}

// The happy path: HTML and CSS in, a PNG file out.
func ExampleRenderPNG() {
	var buf bytes.Buffer
	err := raster.RenderPNG(&buf, `<div class="card">Hello</div>`, `.card{width:40px;height:20px;background:#36c}`,
		&raster.HTMLOptions{Width: 64, Height: 32})
	fmt.Println(err, string(buf.Bytes()[1:4]))
	// Output: <nil> PNG
}

// Time draws a page a moment into its animations; ReducedMotion picks the
// preference the style sheet asks about.
func ExampleHTMLOptions() {
	css := `div{width:4px;height:4px;background:#f00;animation:fade 1s linear forwards}
@keyframes fade{to{background:#00f}}`
	for _, t := range []float64{0, 1000} {
		img, _ := raster.RenderHTML(`<body style="margin:0"><div></div>`, css, &raster.HTMLOptions{Width: 4, Height: 4, Time: t})
		fmt.Println(img.NRGBAAt(1, 1))
	}
	// Output:
	// {255 0 0 255}
	// {0 0 255 255}
}
