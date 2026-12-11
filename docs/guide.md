# Using onerender

The one-call paths in `render`, nested documents, and the `Page` API underneath them.

## HTML to a tagged PDF

```
go get recursiveai.org/go/onerender
go mod tidy
CGO_ENABLED=0 go build -o invoice .
```

```go
package main

import (
	"bytes"
	"fmt"
	"log"
	"os"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender/pdf"
	"recursiveai.org/go/onerender/render"
)

func main() {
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

	if err := os.WriteFile("invoice.pdf", out.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}
```

It prints `pages: 1` and `tagged: true language: en`. The same code, without the file write, is `ExamplePDF` in package `render`, and `go test` runs it. `@page` rules, margin boxes, page counters, links, bookmarks and a structure tree (headings, lists, tables, figures with alternative text) are part of the happy path; `pdf.Writer` is the low level, for display lists and paged documents of your own (a program that uses only it links no fonts).

## HTML to a PNG

```go
package main

import (
	"log"
	"os"

	"recursiveai.org/go/onerender/render"
)

func main() {
	f, err := os.Create("card.png")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	err = render.PNG(f, `<div class="card">Hello</div>`, `.card { width: 40px; height: 20px; background: #36c }`,
		render.Options{Width: 64, Height: 32})
	if err != nil {
		log.Fatal(err)
	}
}
```

`render.HTML` returns the `*image.NRGBA` instead, and `render.Pages` paginates into one image per page.

## Nested documents

An `iframe`, `object` or `embed` that names an HTML document shows it, laid out as a page of its own with the element's content box as its viewport. The library never fetches: the host answers with `Options.Documents`, a `DocumentResolver` that maps an absolute address (the `src` or `data`, resolved against `Options.BaseURL`) to the document's source. `srcdoc` and `data:` documents need no resolver, and nesting depth and frame count are bounded.

```go
package main

import (
	"log"
	"os"

	"recursiveai.org/go/onerender/render"
)

func main() {
	docs := map[string]string{
		"https://example.test/card.html": `<body style="margin:0;background:#36c"><h1 style="color:white">Card</h1>`,
	}
	f, err := os.Create("frame.png")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	err = render.PNG(f, `<body style="margin:0"><iframe src="card.html" style="border:0;width:120px;height:60px"></iframe>`, "",
		render.Options{Width: 160, Height: 80, BaseURL: "https://example.test/index.html",
			Documents: func(address string) (string, bool) { h, ok := docs[address]; return h, ok }})
	if err != nil {
		log.Fatal(err)
	}
}
```

The 120 by 60 frame is filled with the nested document's blue background (`ExampleOptions_documents` in package `render` checks the pixels).

## The page API: change sets and layout queries

The happy paths sit on `onerender.Page`, which keeps its box and fragment trees between changes. Edit the document through onehtml, hand the page the change set, and only what the change reached is restyled and laid out. Geometry queries answer synchronously.

```go
package main

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

func main() {
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0"><div id=a style="height:50px"></div><div id=b style="height:50px"></div>`))
	page := onerender.NewPage(onerender.Options{Width: 200, Height: 200})
	if err := page.LoadDocument(doc); err != nil {
		panic(err)
	}
	page.Layout()
	name := func(x, y float64) string {
		v, _ := page.Tree().Attr(page.ElementFromPoint(x, y), "id")
		return v
	}
	fmt.Println("before:", name(10, 60))

	// Grow #a: the change set tells the page what to restyle and lay out.
	a := doc.DocumentElement().LastChild().FirstChild()
	ed := doc.Edit()
	_ = ed.SetStyle(a, "height", "80px", false)
	cs := ed.Commit()
	if _, err := page.Update(cs.New, cs); err != nil {
		panic(err)
	}
	page.Layout()
	fmt.Println("after:", name(10, 60), name(10, 100))
}
```

It prints `before: b` and `after: a b` (`ExamplePage_Update` in the root package). From a page you paint a display list (`page.Paint`), draw it with `raster`, patch animated transforms and opacities without a relayout (`page.PatchAnimations`), dispatch pointer and key input, and paginate (`page.Paginate`). A `Tree`/`Builder` front end makes the same page from Go calls, with no HTML.
