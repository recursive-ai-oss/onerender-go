// Package pdf writes tagged PDF files from onerender display lists.
//
// It is built on the same public pieces as [recursiveai.org/go/onerender/raster]:
// a [onerender.DisplayList] painted from a page, with its tag scopes, and the
// paged fragments of a document. The file is made with onepdf's object model.
//
// # Two layers
//
// [HTML] and [Bytes] are the happy path: HTML and CSS in, a paged, tagged PDF
// out, with print style sheets, margin boxes, links and an optional outline.
// [Writer] is the low level: add any display list as a page, or a region of
// one as a page, name destinations, declare names, add bookmarks, finish.
//
// # What becomes what
//
// Boxes, borders, shadows without blur, gradients, images, glyph runs, clips,
// transforms, opacity and blend groups are written as PDF vector content.
// What PDF cannot express (filters other than opacity, blurred shadows, text
// shadows, masks, inline SVG) is rasterized with [recursiveai.org/go/onerender/raster]
// at [Options.RasterDPI] and placed as an image; each such island is reported
// as a diagnostic.
//
// Text is real text: each glyph run is shown in its font with the source text
// attached, so extraction returns the text as written. Tagging follows the
// painter's tag scopes: headings, paragraphs, lists, tables, figures with
// alternative text, links; everything painted outside a tag, such as the page
// background and margin boxes, is marked as an artifact.
//
// # Determinism
//
// The same input and options give the same bytes. The package reads no clock:
// the creation date comes from [Metadata.Created] and is absent by default.
//
// # Untrusted input
//
// Documents, lists and options are untrusted. Page count, page size, island
// pixels, graphics-state nesting and structure depth are bounded; no input
// panics.
package pdf
