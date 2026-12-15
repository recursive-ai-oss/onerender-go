# onerender

[Website](https://recursiveai.org/onerender/) · [Docs](https://recursiveai.org/onerender/go/docs/) · [Cookbook](https://recursiveai.org/onerender/go/cookbook/)

**HTML and CSS to tagged PDF, PNG or a display list in pure Go: no browser to install or drive, no cgo, no JavaScript engine.** A real layout engine (flow, floats, flex, grid, tables, multi-column, paged media) that you link into your program and run in a few milliseconds.

If you make invoices, reports, social cards or email previews from HTML today, you are probably running headless Chrome through chromedp or shelling out to wkhtmltopdf. onerender replaces that with a library call: one static binary, the same bytes on every machine, and a PDF that is tagged for accessibility (headings, lists, tables, figures with alternative text, links, bookmarks).

## See it work

```go
package main

import (
	"log"
	"os"

	"recursiveai.org/go/onerender/pdf"
	"recursiveai.org/go/onerender/render"
)

func main() {
	const html = `<html lang="en"><title>Invoice 17</title>
<h1>Invoice 17</h1>
<p>Total due: <b>$42</b>. Pay at <a href="https://example.com/pay">the payment page</a>.</p>`
	const css = `body { font: 16px "Liberation Sans"; margin: 2em } h1 { color: #36c }`

	f, err := os.Create("invoice.pdf")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if _, err := render.PDF(f, html, css, render.Options{}, render.PDFOptions{File: pdf.Options{Page: pdf.Letter}}); err != nil {
		log.Fatal(err)
	}
}
```

That writes a one-page tagged PDF with the default fonts (`ExamplePDF` in package `render` runs the same code and checks the result). A PNG is as short: `render.PNG(w, html, css, render.Options{Width: 800, Height: 600})`. The same page can also be held as a live document, edited, hit-tested and repainted incrementally; see the [guide](docs/guide.md).

## Why onerender

- **No browser.** Nothing to install, launch, pool or kill; it builds with `CGO_ENABLED=0` and cross-compiles. Text shapes through [onefont](https://github.com/recursive-ai-oss/onefont-go), HTML and the cascade come from [onehtml](https://github.com/recursive-ai-oss/onehtml-go), images from [oneimage](https://github.com/recursive-ai-oss/oneimage-go).
- **Browser-like layout.** Block and inline flow, floats, positioning, flexbox, grid, tables, multi-column and paged media (`@page`, margin boxes, page counters), with form controls that look like Chrome's. Layout is checked against Chrome-derived expectations ([conformance](docs/conformance.md)).
- **Fast and retained.** A 1,000-node UI lays out in about 6 ms and renders to pixels in about 10 ms; a 50-page report paginates in under 10 ms; a hover or text change relayouts in well under a millisecond ([numbers and method](docs/performance.md)).
- **Deterministic and safe on untrusted input.** The same document, viewport, fonts and time give the same geometry, display list, pixels and PDF bytes on every platform; limits bound boxes, pages and raster size, and no input panics or hangs ([limits](docs/limits.md)).
- **More than a renderer.** Hit testing, DOM-standard events, form controls, CSS transitions and animations, and accessibility facts, for programs that embed HTML UI.

It runs no scripts and fetches nothing: the host passes the clock and every resource. What it leaves out is listed in [limits](docs/limits.md).

## Install

```
go get recursiveai.org/go/onerender
```

Go 1.24 or newer. The default fonts (Liberation, Carlito, Caladea) are included; CJK, emoji and the Noto scripts are separate modules you import for their side effect ([packages](docs/packages.md)).

## Where to go

- [Guide](docs/guide.md): PDF, PNG and paged images in one call, nested documents, and the `Page` API with change sets and layout queries.
- [Hosting a page in a window](docs/hosting.md): clipboard, drags, spell checking, media preferences, emoji and installed fonts, find in page, dialogs and more.
- [Packages](docs/packages.md): `render`, `raster`, `pdf`, `accessibility` and the font modules.
- [Performance](docs/performance.md), [conformance](docs/conformance.md) and [limits](docs/limits.md).
- [Changelog](CHANGELOG.md) and the API reference on [pkg.go.dev](https://pkg.go.dev/recursiveai.org/go/onerender).

## Licence

Licensed under MIT or Apache-2.0 at your option; the font data modules are `(MIT OR Apache-2.0) AND OFL-1.1`. Copyright Recursive AI, LLC.
