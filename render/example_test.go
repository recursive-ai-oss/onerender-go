package render_test

import (
	"bytes"
	"errors"
	"fmt"
	"log"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/pdf"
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

// A page of HTML and CSS becomes a tagged PDF in one call. The README leads
// with this code.
func ExamplePDF() {
	const html = `<html lang="en"><title>Invoice 17</title>
<h1>Invoice 17</h1>
<p>Total due: <b>$42</b>. Pay at <a href="https://example.com/pay">the payment page</a>.</p>`
	const css = `body { font: 16px "Liberation Sans"; margin: 2em } h1 { color: #36c }`

	var out bytes.Buffer
	res, err := render.PDF(&out, html, css, render.Options{}, render.PDFOptions{File: pdf.Options{Page: pdf.Letter}})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("pages:", res.Pages)

	doc, _ := onepdf.OpenBytes(out.Bytes())
	fmt.Println("tagged:", doc.IsTagged(), "language:", doc.Language())
	// Output:
	// pages: 1
	// tagged: true language: en
}

// PDFBytes returns the whole file or nothing. A PDF/UA-1 claim needs a title
// and a language, which the document's title element and lang attribute
// supply here; the file is refused when they are missing.
func ExamplePDFBytes() {
	po := render.PDFOptions{File: pdf.Options{
		Profile:  pdf.PDFUA1,
		Metadata: pdf.Metadata{Author: "Accounts", Subject: "Invoice"},
	}}
	file, res, err := render.PDFBytes(`<html lang="en"><title>Invoice 17</title><h1>Invoice 17</h1>`, "", render.Options{}, po)
	fmt.Println(err, res.Pages, bytes.HasPrefix(file, []byte("%PDF-")))

	_, _, err = render.PDFBytes(`<h1>Untitled</h1>`, "", render.Options{}, po)
	fmt.Println(errors.Is(err, pdf.ErrProfile))
	// Output:
	// <nil> 1 true
	// true
}

// Outline writes a bookmark for each heading, and the link policy keeps only
// the links that stay inside the document.
func ExamplePDF_outline() {
	const html = `<html lang="en"><title>Guide</title>
<h1>One</h1><p><a href="#two">next</a> <a href="https://example.com/">site</a></p>
<h1 id="two" style="break-before:page">Two</h1>`
	po := render.PDFOptions{File: pdf.Options{Links: pdf.LinksInternalOnly}, Outline: &render.OutlineOptions{}}
	file, res, err := render.PDFBytes(html, "", render.Options{}, po)
	if err != nil {
		log.Fatal(err)
	}
	doc, _ := onepdf.OpenBytes(file)
	links := 0
	for pg := range doc.Pages() {
		links += len(pg.Links())
	}
	fmt.Println("pages:", res.Pages, "bookmarks:", len(doc.Outline()), "links:", links)
	// Output: pages: 2 bookmarks: 2 links: 1
}

// An iframe, object or embed shows the HTML document the host supplies for
// its address; srcdoc and data: documents need no resolver. The nested page
// is laid out with the frame's content box as its viewport.
func ExampleOptions_documents() {
	docs := map[string]string{
		"https://example.test/card.html": `<body style="margin:0;background:#36c">`,
	}
	o := render.Options{Width: 8, Height: 8, BaseURL: "https://example.test/index.html",
		Documents: func(address string) (string, bool) { h, ok := docs[address]; return h, ok }}
	img, err := render.HTML(`<body style="margin:0"><iframe src="card.html" style="display:block;border:0;width:4px;height:4px"></iframe>`, "", o)
	fmt.Println(err, img.NRGBAAt(1, 1), img.NRGBAAt(6, 6))
	// Output: <nil> {51 102 204 255} {255 255 255 255}
}
