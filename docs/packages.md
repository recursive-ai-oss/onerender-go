# Packages

| Package | What it is |
|---|---|
| `recursiveai.org/go/onerender` | The engine: style, layout, paint, display list, hit testing, events, forms, animations, paged media. The low level. |
| `onerender/render` | HTML and CSS to an image, a PNG file or paginated images in one call, with the default fonts. |
| `onerender/raster` | Draws a display list into pixels on the CPU. |
| `onerender/pdf` | Display lists and paged documents to tagged PDF on onepdf, with link annotations, destinations, outline, XMP and PDF/UA-1 or PDF/A-2a claims. |
| `onerender/accessibility` | The facts of a laid-out page an accessibility checker reads: boxes, text boxes, paint order, the colour behind text. |
| `onerender/defaultfonts` | Liberation Sans, Serif and Mono, Carlito, Caladea and Noto Sans Symbols 2 (as a symbol fallback), imported for their side effect. |
| `onerender/fonts/noto`, `fonts/cjk`, `fonts/emoji` | Opt-in script coverage: 29 Noto script packages (Noto Sans, and Noto Serif for Tibetan) in `fonts/noto`, Noto Sans CJK in `fonts/cjk` (about 40 MB of font data) and Noto Color Emoji in `fonts/emoji` (about 10 MB). Each is its own module, installed with `go get recursiveai.org/go/onerender/fonts/cjk` and imported for its side effect (`import _ "recursiveai.org/go/onerender/fonts/cjk"`), so their size is yours to choose. |
