# onerender

**onerender has zero third-party dependencies: it is pure Go with no cgo and no browser, built on the standard library and its own sibling modules (onehtml, onefont, oneimage and onepdf).** It turns HTML and CSS into tagged PDFs, images and retained display lists. It is a retained, incremental layout and rendering engine (flow, floats, positioning, flex, grid, tables, multi-column, paged media) with a CPU rasterizer, hit testing, DOM-standard events, form controls and CSS transitions and animations, and it has no JavaScript runtime. Text shapes through onefont, HTML and the cascade come from onehtml, images come from oneimage, and PDF objects come from onepdf.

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

## Packages

| Package | What it is |
|---|---|
| `recursiveai.org/go/onerender` | The engine: style, layout, paint, display list, hit testing, events, forms, animations, paged media. The low level. |
| `onerender/render` | HTML and CSS to an image, a PNG file or paginated images in one call, with the default fonts. |
| `onerender/raster` | Draws a display list into pixels on the CPU. |
| `onerender/pdf` | Display lists and paged documents to tagged PDF on onepdf, with link annotations, destinations, outline, XMP and PDF/UA-1 or PDF/A-2a claims. |
| `onerender/accessibility` | The facts of a laid-out page an accessibility checker reads: boxes, text boxes, paint order, the colour behind text. |
| `onerender/defaultfonts` | Liberation Sans, Serif and Mono, Carlito, Caladea and Noto Sans Symbols 2 (as a symbol fallback), imported for their side effect. |
| `onerender/fonts/noto`, `fonts/cjk`, `fonts/emoji` | Opt-in script coverage: 29 Noto script packages (Noto Sans, and Noto Serif for Tibetan) in `fonts/noto`, Noto Sans CJK in `fonts/cjk` (about 40 MB of font data) and Noto Color Emoji in `fonts/emoji` (about 10 MB). Each is its own module, installed with `go get recursiveai.org/go/onerender/fonts/cjk` and imported for its side effect (`import _ "recursiveai.org/go/onerender/fonts/cjk"`), so their size is yours to choose. |

## Parity with the reference library

onerender is written for Go from the specifications. It is judged by an internal conformance suite, a language-neutral set of cases with Chrome-derived expectations that the reference .NET library ([onerender-csharp](https://github.com/recursive-ai-oss/onerender-csharp)) is judged by too. onerender passes every case the reference library passes, measured against RecursiveAI.OneRender 1.7.0-preview.10. The table lists, per suite, the cases the reference passes, how many of them onerender passes, and onerender's deviations on those cases, which is 0 in every suite.

| Suite | Reference passes | onerender passes them | onerender deviations on them |
|---|--:|--:|--:|
| accessibility | 15 | 15 | 0 |
| animation | 94 | 94 | 0 |
| builder | 72 | 72 | 0 |
| displaylist | 46 | 46 | 0 |
| events | 87 | 87 | 0 |
| flex | 79 | 79 | 0 |
| fonts | 2 | 2 | 0 |
| forms | 148 | 148 | 0 |
| grid | 70 | 70 | 0 |
| hit | 36 | 36 | 0 |
| interaction | 44 | 44 | 0 |
| layout | 270 | 270 | 0 |
| mutation | 28 | 28 | 0 |
| paged | 354 | 354 | 0 |
| paint | 86 | 86 | 0 |
| pdf | 106 | 106 | 0 |
| raster | 747 | 747 | 0 |
| safety | 276 | 276 | 0 |
| style | 184 | 184 | 0 |
| tables | 165 | 165 | 0 |
| text | 85 | 85 | 0 |
| **Total** | **2994** | **2994** | **0** |

The rows are counted from the suite's results for both libraries at each release.

## Speed

Absolute floors, because no pure-Go engine does this to compare against. Measured with `testing.B -benchmem` on a bench-class run of this release (the whole machine, load 1.9 before and at most 2.4 during), after a correctness run of the same tree: AMD Ryzen 9 7950X3D (16 cores, 32 threads, `GOMAXPROCS` 24), 124 GB, go1.26.8 linux/amd64, `-count 3`; the ranges are the three runs.

| Row | Floor | Result |
|---|---|---|
| 1,000-node UI, hover restyle, text change, or subtree relayout, with display-list update (frame loop) | ≤ 1 ms, 0 B | 341–367 µs, 0 B, 0 allocs |
| The same on the layout tree alone (hover / text / subtree) | ≤ 1 ms, 0 B | 37 / 25 / 38–39 µs, 0 B |
| The same through an onehtml document edit (hover / text / subtree) | ≤ 1 ms | 114–118 / 64–65 / 108–117 µs (bytes are onehtml's snapshot copy: 98–120 KB) |
| 1,000 elements animating transform and opacity, one frame | ≤ 1.5 ms, 0 B | 832–845 µs, 0 B |
| 1,000-node UI: load and full layout | ≤ 20 ms | 6.2–6.4 ms |
| 1,000-node UI to pixels, 1280×800, one `render.HTML` call | ≤ 20 ms | 9.5–10.5 ms (rasterizing alone 3.7–4.2 ms) |
| Event dispatch to one listener | ≤ 1 µs | 328–344 ns |
| 50-page report: paginate | ≤ 100 ms | 8.6–9.4 ms |
| 10,000-row table: load and layout | ≤ 1.5 s | 0.55–0.58 s |
| 10,000-row table: one-cell edit relayout | ≤ 10 ms | 5.6–5.9 ms |

PDF output, for information (no floor): an invoice page 4.4–5.0 ms; a 50-page report 130–134 ms; a 10,000-row table 0.90–0.91 s.

## Determinism and limits

The same document, viewport, fonts and time give the same geometry, display list and pixels on every platform, and the same PDF bytes. Output order is document order; nothing depends on map iteration or the number of goroutines.

HTML, CSS, fonts, images and options are untrusted input. Layout, paint, hit testing and event dispatch use explicit bounds rather than recursion on document depth; box count, line count, text size, floats, layout work, page count and raster size are limited by `onerender.Limits` (see `DefaultLimits`) and the options of each package, and a limit is reported as an error matching `onerender.ErrLimit`. The library has no clock, network or file access: the host passes the time (default 0) and a resolver for stylesheets, images and fonts, and reads the diagnostics for what was left out. It uses no cgo and no `unsafe`.

## What it does not do

No JavaScript and no networking. Date, time and colour pickers, the file input, `datalist`, CSS footnotes, scroll-driven animations, view transitions, `@starting-style`, MathML, `contenteditable`, video, audio and `<canvas>` are not implemented. GPU drawing of the display list belongs to the host. The reference library's pluggable layout-engine interfaces and layout explanation tracing have no Go API.

## Requirements and licence

Go 1.24 or newer. Licensed under MIT or Apache-2.0 at your option; the font data modules are `(MIT OR Apache-2.0) AND OFL-1.1`. Copyright Recursive AI, LLC.
