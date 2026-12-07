# Changelog

All notable changes to this module are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the module follows [Semantic Versioning](https://semver.org/).

## Unreleased

## 1.0.1 - 2026-12-07

### Fixed
- `pdf`: the root of the page tree now records its page count. Files written by `render.PDF` and `pdf.Writer` had `/Count 0` there, which PDF tools reject as an invalid page count (ISO 32000-1 section 7.7.3.2). Tests re-open every shape of file, empty, one page and many, and check `/Type`, `/Kids`, `/Parent` and `/Count` on each node.
- The font modules `fonts/noto`, `fonts/cjk` and `fonts/emoji` required `recursiveai.org/go/onerender v0.0.0`, so `go get` of them failed. They now require a released version of the engine, with a complete `go.sum`, and install from the module proxy.

### Changed
- Documentation: the README names the font modules' install lines, sizes and contents exactly.

## 1.0.0 - 2026-12-07

First release. onerender is a pure-Go HTML and CSS layout and rendering engine with zero third-party dependencies: no cgo, no browser, and only the standard library and the sibling modules onehtml, onefont, oneimage and onepdf.

### Added
- `onerender`: style resolution on onehtml's cascade, plus a Go `Tree`/`Builder` front end that needs no HTML. Retained, incremental layout of block and inline flow, floats, positioning, flex, grid (with subgrid), tables, multi-column, ruby, vertical writing modes and paged media. Change sets restyle and relayout only what changed, and the result equals a full recompute.
- Display list with stable item IDs, damage regions, and in-place patching of transform and opacity; hit testing; DOM-standard events with capture, target and bubble phases; focus; scrolling and scroll snap; text selection and editing.
- Form controls with Chrome's current default look: text-like inputs, `textarea`, buttons, checkbox, radio, `select`, range, `progress`, `meter` and `fieldset`.
- CSS transitions and animations (including motion path and registered custom properties), timed by the host.
- `onerender/render`: HTML and CSS to an image, a PNG or paginated images in one call.
- `onerender/raster`: CPU rasterizer for the display list.
- `onerender/pdf`: tagged PDF output with `@page` rules, margin boxes, page counters, links, destinations, bookmarks, XMP, and PDF/UA-1 and PDF/A-2a claims, from one call (`render.PDF`) or the low-level `pdf.Writer`, which links no fonts.
- `onerender/accessibility`: laid-out page facts for accessibility checkers.
- `onerender/defaultfonts` (Liberation, Carlito, Caladea, Noto Sans Symbols 2), and the opt-in font modules `fonts/noto`, `fonts/cjk` and `fonts/emoji`.
- Limits on box, line, text, float, layout-work, page and raster sizes, reported as errors matching `ErrLimit`; deterministic output on every platform.

### Not included
- JavaScript, networking, GPU drawing, date, time and colour pickers, the file input, `datalist`, CSS footnotes, scroll-driven animations, view transitions, `@starting-style`, MathML, `contenteditable`, video, audio and `<canvas>`.
