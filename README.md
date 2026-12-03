# onerender

**onerender turns HTML and CSS into tagged PDFs, images and retained display lists in pure Go: no cgo, no browser, no JavaScript runtime.** It is a retained, incremental layout and rendering engine (flow, floats, positioning, flex, grid, tables, multi-column, paged media) with a CPU rasterizer, hit testing, DOM-standard events, form controls and CSS transitions and animations. Text shapes through onefont, HTML and the cascade come from onehtml, images and PDF objects come from oneimage and onepdf.

## HTML to a tagged PDF

```
go get recursiveai.org/go/onerender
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
)

func main() {
	const html = `<html lang="en"><title>Invoice 17</title>
<h1>Invoice 17</h1>
<p>Total due: <b>$42</b>. Pay at <a href="https://example.com/pay">the payment page</a>.</p>`
	const css = `body { font: 16px "Liberation Sans"; margin: 2em } h1 { color: #36c }`

	var out bytes.Buffer
	res, err := pdf.HTML(&out, html, css, pdf.Options{Page: pdf.Letter})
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

It prints `pages: 1` and `tagged: true language: en`. The same code, without the file write, is `ExampleHTML` in package `pdf`, and `go test` runs it. `@page` rules, margin boxes, page counters, links, bookmarks and a structure tree (headings, lists, tables, figures with alternative text) are part of the happy path; `pdf.Writer` is the low level.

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
| `onerender/fonts/noto`, `fonts/cjk`, `fonts/emoji` | Opt-in script coverage: 29 Noto Sans scripts, Noto Sans CJK, Noto Color Emoji. Separate modules, so their size is yours to choose. |

## Parity with the reference library

onerender is written for Go from the specifications. It is checked against the same conformance kit as the reference .NET library ([onerender-csharp](https://github.com/recursive-ai-oss/onerender-csharp)): onerender-kit holds language-neutral cases with Chrome-derived expectations, and every library runs them through its own adapter. The table counts kit cases per suite. "Go records a deviation" means the reference passes the case and Go fails it with a documented reason; "Go unrecorded" would be a failure with none. Go passes every case the reference passes, except for 11 recorded deviations: 7 cases in `pdf` that need embedded font programs (not yet written), and 4 raster cases (Chrome's anti-aliased one-pixel borders at a 1.5 device scale, native control faces in a dark colour scheme, and two web-platform reftests, on table group margins and hanging `text-indent`).

| Suite | Cases | Reference passes | Go passes | Of the reference's passes: Go passes | Go records a deviation | Go unrecorded |
|---|--:|--:|--:|--:|--:|--:|
| accessibility | 27 | 13 | 24 | 13 | 0 | 0 |
| animation | 97 | 69 | 93 | 69 | 0 | 0 |
| builder | 74 | 58 | 74 | 58 | 0 | 0 |
| displaylist | 46 | 46 | 46 | 46 | 0 | 0 |
| events | 89 | 28 | 88 | 28 | 0 | 0 |
| flex | 81 | 74 | 81 | 74 | 0 | 0 |
| fonts | 37 | 2 | 33 | 2 | 0 | 0 |
| forms | 161 | 112 | 148 | 112 | 0 | 0 |
| grid | 71 | 57 | 69 | 57 | 0 | 0 |
| hit | 37 | 30 | 33 | 30 | 0 | 0 |
| interaction | 44 | 29 | 44 | 29 | 0 | 0 |
| layout | 322 | 224 | 280 | 224 | 0 | 0 |
| mutation | 28 | 24 | 28 | 24 | 0 | 0 |
| paged | 446 | 305 | 377 | 305 | 0 | 0 |
| paint | 89 | 75 | 89 | 75 | 0 | 0 |
| pdf | 113 | 106 | 106 | 99 | 7 | 0 |
| raster | 947 | 608 | 700 | 604 | 4 | 0 |
| safety | 285 | 267 | 276 | 267 | 0 | 0 |
| style | 217 | 97 | 136 | 97 | 0 | 0 |
| tables | 172 | 128 | 171 | 128 | 0 | 0 |
| text | 132 | 84 | 127 | 84 | 0 | 0 |
| **Total** | **3515** | **2436** | **3023** | **2425** | **11** | **0** |

The cases neither library passes are recorded deviations in each adapter's list, each with its reason; one `style` case (computed custom-property values) is reported unsupported by the Go adapter. The table is printed by `tools/parity_table.py` from the kit's result files (reference library 1.5.0-preview.5; Go on this repository's head, `bin/kit run --adapter onerender-go`).

## Speed

Absolute floors, because no pure-Go engine does this to compare against. Measured with `testing.B -benchmem` on a bench-class run (the whole machine, load 1.5 before and at most 1.3 during) of the tree as it stood before PDF output was added, after a kit run of that tree with no unrecorded failures: AMD Ryzen 9 7950X3D (16 cores, 32 threads), 124 GB, go1.26.8 linux/amd64, `-count 3`; the ranges are the three runs.

| Row | Floor | Result |
|---|---|---|
| 1,000-node UI, hover restyle, text change, or subtree relayout, with display-list update (frame loop) | ≤ 1 ms, 0 B | 335–341 µs, 0 B, 0 allocs |
| The same on the layout tree alone (hover / text / subtree) | ≤ 1 ms, 0 B | 35 / 24 / 36 µs, 0 B |
| The same through an onehtml document edit (hover / text / subtree) | ≤ 1 ms | 126 / 48–56 / 122–125 µs (bytes are onehtml's snapshot copy: 98–130 KB) |
| 1,000 elements animating transform and opacity, one frame | ≤ 1.5 ms, 0 B | 829–837 µs, 0 B |
| 1,000-node UI: load and full layout | ≤ 20 ms | 9.9–10.0 ms |
| 1,000-node UI to pixels, 1280×800, one `render.HTML` call | ≤ 20 ms | 13.9–14.1 ms (rasterizing alone 3.5–3.7 ms) |
| Event dispatch to one listener | ≤ 1 µs | 322–337 ns |
| 50-page report: paginate | ≤ 100 ms | 7.6–7.8 ms |
| 10,000-row table: load and layout | ≤ 1.5 s | 0.81–0.89 s |
| 10,000-row table: one-cell edit relayout | ≤ 10 ms | 5.15–5.28 ms |

## Determinism and limits

The same document, viewport, fonts and time give the same geometry, display list and pixels on every platform, and the same PDF bytes. Output order is document order; nothing depends on map iteration or the number of goroutines.

HTML, CSS, fonts, images and options are untrusted input. Layout, paint, hit testing and event dispatch use explicit bounds rather than recursion on document depth; box count, line count, text size, floats, layout work, page count and raster size are limited by `onerender.Limits` (see `DefaultLimits`) and the options of each package, and a limit is reported as an error matching `onerender.ErrLimit`. The library has no clock, network or file access: the host passes the time (default 0) and a resolver for stylesheets, images and fonts, and reads the diagnostics for what was left out. It uses no cgo and no `unsafe`.

## What it does not do

No JavaScript and no networking. Vertical writing modes, date, time and colour pickers, the file input, `datalist`, CSS footnotes, scroll-driven animations, view transitions, `@starting-style`, `@property`-registered animation, MathML, `contenteditable`, video, audio and `<canvas>` are not implemented. GPU drawing of the display list belongs to the host. The reference library's pluggable layout-engine interfaces and layout explanation tracing have no Go API. PDF output does not yet embed font programs; subset embedding is on its way from onepdf.

## Requirements and licence

Go 1.24 or newer. Licensed under MIT or Apache-2.0 at your option; the font data modules are `(MIT OR Apache-2.0) AND OFL-1.1`. Copyright Recursive AI, LLC.
