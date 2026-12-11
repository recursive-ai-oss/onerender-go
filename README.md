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

## Hosting a page in a window

A desktop host feeds the page what the window system knows, through the same `Page`:

- **Clipboard.** `copy`, `cut` and `paste` are events with `Event.ClipboardData`, a `DataTransfer`. Pass a `Clipboard` that also implements `DataClipboard` to carry HTML, files and custom formats; a listener that sets data and cancels `copy` or `cut` decides what is copied.
- **Drags from outside.** `BeginExternalDrag`, `MoveExternalDrag`, `DropExternalDrag` and `CancelDrag` run `dragenter`, `dragover`, `dragleave` and `drop`; the return values are the drop effect to report to the system.
- **Spell checking.** `Page.SetSpellingHost` takes a host that checks one paragraph at a time and answers through `Page.CompleteSpellCheck`; text inputs, textareas and editing hosts are checked by the `spellcheck` attribute's rules, misspellings are drawn as a squiggle or as `::spelling-error` styles, and `MisspellingAt`, `SpellingSuggestions` and `ReplaceMisspelling` serve a context menu.
- **Environment.** `Options.Media` and `Page.SetMedia` state the user's preferences (colour scheme, reduced motion, contrast, forced colors with a host system-colour palette, pointer). Under forced colors a link takes `LinkText` (`VisitedText` once visited) and every colour the author wrote is replaced by the palette, except a system colour the author named (`a { color: ButtonText }` stays); `Page.Resize` keeps listeners, focus, hover, form state, scroll positions and an open drop-down across a change of size or device pixel ratio; `Page.GetAppRegion` answers where a window may be dragged; `Page.MatchMedia` follows a query as they change.
- **Colour emoji and installed fonts.** `SystemFonts` is the machine's font set; add `ColorEmojiFont` (the installed Apple Color Emoji, Segoe UI Emoji or Noto Color Emoji, read on the first emoji), `LanguageFallback` (fallback by character and language) and `SystemFontFiles` (a face index for `.ttc` and `.otc` files). Installed files may be up to 512 MiB, web fonts keep their smaller limit. Emoji take the colour face by UTS #51 (default presentation, U+FE0F and U+FE0E, `font-variant-emoji`), and COLR v0 and v1, sbix and CBDT bitmaps and SVG glyphs draw in their own colours in `raster` and as images in `pdf`.
- **Forms.** `ReportValidity` focuses the first invalid control and shows Chrome's message in a bubble (`Page.Bubble`); `SetNavigationStart` sets where Tab continues from; `ReloadFrames` makes frames ask for their documents again; `UsedUserSelect` answers `user-select` per element.
- **Find in page.** `Page.FindText` searches across inline elements and in text-control values, highlights the matches with `::search-text` (the active one `::search-text:current`; author rules apply), selects and scrolls to the active one, and `FindNext` and `FindPrevious` move on. Matches in a closed `details` or `hidden=until-found` content reveal it: `beforematch` fires, and the page asks the host to make the attribute edits through `SetAttributeEditor`.
- **Animated images.** GIF and WebP animations play with the page clock (`Advance`, `SetTime`): a frame change is a repaint, `ImagesAnimating` and `NextImageFrameTime` tell a host loop when to wake, and images off screen wait.
- **Dialogs, popovers, resize and form data.** `ShowModal` makes the rest of the page inert and moves focus into the dialog, Escape cancels and closes it and focus goes back; popovers (`popovertarget` and `commandfor` buttons, light dismiss, `beforetoggle` and `toggle`) work the same way, `resize` handles drag with the pointer (`IsOverResizeHandle` for the cursor), `SetSubmitHandler` receives the entries of a submission after `formdata` listeners added theirs, and `SetAutofilled` marks controls the host filled in for `:autofill`.
- **Hosts that draw on their own surface.** `raster.RasterizeColorGlyph` renders one colour glyph to pixels for upload, `KeyInput.TextFollows` marks a key whose text arrives as a separate event, and a host that reports no fine pointer keeps the resize handles (drawn as the small phone mark), which a finger drags, and `Options.NoResizeHandles` turns them off for platforms that show none.
- **Visited links and scroll controls.** `Page.SetVisitedURLs` tells the page which addresses the host has visited, so `:visited` colours apply (and nothing else, as CSS Selectors 4 requires); `::scroll-button()`, `::scroll-marker` and `::scroll-marker-group` boxes are laid out, painted and activated, and the accessibility facts carry live regions (`Node.Live`, `LiveRoot`, `LiveAtomic`, `LiveRelevant`, `Busy`).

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

onerender is written for Go from the specifications. It is judged by an internal conformance suite, a language-neutral set of cases with Chrome-derived expectations that the reference .NET library ([onerender-csharp](https://github.com/recursive-ai-oss/onerender-csharp)) is judged by too. Measured against RecursiveAI.OneRender 1.7.0, the reference passes 3,248 of the suite's cases and onerender passes 3,245 of those. The other 3 are recorded deviations, none a failure: the table lists, per suite, the cases the reference passes, how many of them onerender passes, and onerender's deviations on them. Cases the reference does not pass are not counted.

| Suite | Reference passes | onerender passes them | onerender deviations on them |
|---|--:|--:|--:|
| accessibility | 16 | 16 | 0 |
| animation | 97 | 97 | 0 |
| builder | 72 | 72 | 0 |
| displaylist | 46 | 46 | 0 |
| events | 87 | 87 | 0 |
| flex | 80 | 80 | 0 |
| fonts | 5 | 5 | 0 |
| forms | 157 | 156 | 1 |
| grid | 70 | 70 | 0 |
| hit | 37 | 37 | 0 |
| interaction | 44 | 44 | 0 |
| layout | 291 | 291 | 0 |
| mutation | 28 | 28 | 0 |
| paged | 392 | 392 | 0 |
| paint | 86 | 86 | 0 |
| pdf | 111 | 111 | 0 |
| raster | 887 | 885 | 2 |
| safety | 276 | 276 | 0 |
| style | 199 | 199 | 0 |
| tables | 172 | 172 | 0 |
| text | 95 | 95 | 0 |
| **Total** | **3248** | **3245** | **3** |

The 3 are rare layouts and one pseudo-element: balanced multi-column fill (1), absolutely positioned boxes in a right-to-left block inside the columns of a `vertical-rl` multi-column container (1), and the `::selection` background of a placeholder (1).

## Speed

Absolute floors, because no pure-Go engine does this to compare against. Measured with `testing.B -benchmem` on a bench-class run on 5 December 2026, for 1.0.0, and not repeated since (the whole machine, load 1.9 before and at most 2.4 during), after a correctness run of the same tree: AMD Ryzen 9 7950X3D (16 cores, 32 threads, `GOMAXPROCS` 24), 124 GB, go1.26.8 linux/amd64, `-count 3`; the ranges are the three runs.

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

No JavaScript and no networking. CSS footnotes, MathML and `<canvas>` are not implemented. `video` and `audio` need a host to decode and play them (`Page.SetMediaHost`); the controls are painted, not DOM, so style rules cannot reach them; the `:playing`, `:paused`, `:seeking`, `:buffering`, `:stalled`, `:muted` and `:volume-locked` selectors match the element's state. View transitions capture and paint each named element as its box and image, not its ink overflow, and a popover or dialog nested in a stacking context is not lifted out of it. The `::backdrop` of a popover or dialog is not lifted out of an ancestor's stacking context either, and a closing dialog leaves the top layer at once, so it paints in the page's flow while its overlay transition runs. GPU drawing of the display list belongs to the host. The reference library's pluggable layout-engine interfaces and layout explanation tracing have no Go API.

## Requirements and licence

Go 1.24 or newer. Licensed under MIT or Apache-2.0 at your option; the font data modules are `(MIT OR Apache-2.0) AND OFL-1.1`. Copyright Recursive AI, LLC.
