package raster_test

import (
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
	img, err := raster.Render(l, 4, 4, raster.Options{})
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
	img, _ := raster.Render(onerender.NewDisplayList(), 4, 4, raster.Options{Background: color.Black})
	_ = raster.DrawRegion(img, image.Rect(2, 2, 4, 4), l, raster.Options{})
	fmt.Println(img.NRGBAAt(0, 0), img.NRGBAAt(2, 2))
	// Output: {0 0 0 255} {0 0 255 255}
}
