# Limits, determinism and what is not covered

## Determinism and limits

The same document, viewport, fonts and time give the same geometry, display list and pixels on every platform, and the same PDF bytes. Output order is document order; nothing depends on map iteration or the number of goroutines.

HTML, CSS, fonts, images and options are untrusted input. Layout, paint, hit testing and event dispatch use explicit bounds rather than recursion on document depth; box count, line count, text size, floats, layout work, page count and raster size are limited by `onerender.Limits` (see `DefaultLimits`) and the options of each package, and a limit is reported as an error matching `onerender.ErrLimit`. The library has no clock, network or file access: the host passes the time (default 0) and a resolver for stylesheets, images and fonts, and reads the diagnostics for what was left out. It uses no cgo and no `unsafe`.

## What it does not do

No JavaScript and no networking. CSS footnotes and MathML are not implemented. A `canvas` shows the bitmap its host gives it (`Page.SetCanvasImage`); there is no 2D context. `video` and `audio` need a host to decode and play them (`Page.SetMediaHost`); the controls are painted, not DOM, so style rules cannot reach them; the `:playing`, `:paused`, `:seeking`, `:buffering`, `:stalled`, `:muted` and `:volume-locked` selectors match the element's state. View transitions capture and paint each named element as its box and image, not its ink overflow, and a popover or dialog nested in a stacking context is not lifted out of it. The `::backdrop` of a popover or dialog is not lifted out of an ancestor's stacking context either, and a closing dialog leaves the top layer at once, so it paints in the page's flow while its overlay transition runs. GPU drawing of the display list belongs to the host. The reference library's pluggable layout-engine interfaces and layout explanation tracing have no Go API.
