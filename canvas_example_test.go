package onerender_test

import (
	"fmt"
	"image"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A host draws into its own pixels and hands them to the canvas element.
func ExamplePage_SetCanvasImage() {
	doc, err := onehtml.ParseBytes([]byte(`<body style="margin:0"><canvas style="display:block;width:80px"></canvas>`))
	if err != nil {
		panic(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 200, Height: 100})
	if err := p.LoadDocument(doc); err != nil {
		panic(err)
	}
	n, err := doc.SelectFirst("canvas")
	if err != nil {
		panic(err)
	}
	canvas := p.NodeOf(n)
	pix := image.NewRGBA(image.Rect(0, 0, 40, 30))
	fmt.Println(p.SetCanvasImage(canvas, onerender.ImageInfo{Pixels: pix}))
	p.Layout()
	r, _ := p.BoundingClientRect(canvas)
	fmt.Println(r.W, r.H)
	// After drawing again into the same pixels.
	fmt.Println(p.InvalidateCanvas(canvas))
	// Output:
	// true
	// 80 60
	// true
}

// ClearCanvasImage returns the element to the blank canvas of its attributes.
func ExamplePage_ClearCanvasImage() {
	p := onerender.NewPage(onerender.Options{Width: 200, Height: 100, Scripting: true})
	doc, err := onehtml.ParseBytes([]byte(`<body style="margin:0"><canvas width=50 height=20></canvas>`))
	if err != nil {
		panic(err)
	}
	if err := p.LoadDocument(doc); err != nil {
		panic(err)
	}
	n, err := doc.SelectFirst("canvas")
	if err != nil {
		panic(err)
	}
	canvas := p.NodeOf(n)
	p.SetCanvasImage(canvas, onerender.ImageInfo{Width: 120, Height: 90, Handle: 1})
	p.ClearCanvasImage(canvas)
	p.Layout()
	r, _ := p.BoundingClientRect(canvas)
	fmt.Println(r.W, r.H)
	// Output: 50 20
}

// InvalidateCanvas is refused until the canvas has a bitmap.
func ExamplePage_InvalidateCanvas() {
	p := onerender.NewPage(onerender.Options{Width: 200, Height: 100})
	doc, err := onehtml.ParseBytes([]byte(`<canvas></canvas>`))
	if err != nil {
		panic(err)
	}
	if err := p.LoadDocument(doc); err != nil {
		panic(err)
	}
	n, err := doc.SelectFirst("canvas")
	if err != nil {
		panic(err)
	}
	fmt.Println(p.InvalidateCanvas(p.NodeOf(n)))
	// Output: false
}
