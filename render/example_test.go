package render_test

import (
	"bytes"
	"fmt"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/render"
)

// The happy path: HTML and CSS in, a PNG file out.
func ExamplePNG() {
	var buf bytes.Buffer
	err := render.PNG(&buf, `<div class="card">Hello</div>`, `.card{width:40px;height:20px;background:#36c}`,
		render.Options{Width: 64, Height: 32})
	fmt.Println(err, string(buf.Bytes()[1:4]))
	// Output: <nil> PNG
}

// HTML returns the picture as an image to inspect or encode.
func ExampleHTML() {
	img, err := render.HTML(`<body style="margin:0"><div style="width:2px;height:2px;background:#36c"></div>`, "",
		render.Options{Width: 4, Height: 4})
	fmt.Println(err, img.NRGBAAt(1, 1), img.NRGBAAt(3, 3))
	// Output: <nil> {51 102 204 255} {255 255 255 255}
}

// Time draws a page a moment into its animations; ReducedMotion picks the
// preference the style sheet asks about.
func ExampleOptions() {
	css := `div{width:4px;height:4px;background:#f00;animation:fade 1s linear forwards}
@keyframes fade{to{background:#00f}}`
	for _, t := range []float64{0, 1000} {
		img, _ := render.HTML(`<body style="margin:0"><div></div>`, css, render.Options{Width: 4, Height: 4, Time: t})
		fmt.Println(img.NRGBAAt(1, 1))
	}
	// Output:
	// {255 0 0 255}
	// {0 0 255 255}
}

// Diagnose hears about what the render left out: here an image the resolver
// does not have.
func ExampleOptions_Diagnose() {
	_, err := render.HTML(`<img src="logo.png" width=4 height=4>`, "", render.Options{
		Width: 8, Height: 8,
		Diagnose: func(d onerender.Diagnostic) { fmt.Println(d.Kind) },
	})
	fmt.Println(err)
	// Output:
	// missing-resource
	// <nil>
}

// Pages renders every page of a paginated document.
func ExamplePages() {
	html := `<body style="margin:0"><div style="height:150px"></div><div style="break-before:page;height:10px"></div>`
	pages, err := render.Pages(html, "", render.Options{}, onerender.PagedOptions{Width: 100, Height: 100})
	fmt.Println(err, len(pages), pages[0].Bounds().Dx(), pages[0].Bounds().Dy())
	// Output: <nil> 3 100 100
}
