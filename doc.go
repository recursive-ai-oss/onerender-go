// Package onerender lays out and paints HTML and CSS without a browser: a
// styled tree (from a parsed document or built with Go calls) becomes boxes,
// fragments, a retained display list, pages and hit-test answers.
//
// # Hostile input
//
// HTML, CSS, fonts, images and options are untrusted. No input makes a public
// function panic, and none makes the work grow without a bound; what a limit
// cuts off is reported, never silent. There are four outcomes:
//
//   - the page keeps what fits and notes a [DiagLimitExceeded] diagnostic
//     ([Page.DiagnosticReport]); nothing is returned as an error;
//   - the operation returns an error matching [ErrLimit] (every limit error
//     of the module's packages matches this one value, whichever package
//     returned it);
//   - a value outside its range is replaced by the nearest one in range
//     ([NewPage], [Page.Resize], [Page.SetViewport]), or refused with an error
//     matching [ErrInvalidArgument] by [CheckViewport];
//   - a [context.Context] ends a long operation with the context's error
//     ([Page.LayoutContext], [Page.PaintContext], [Page.PaginateContext]).
//
// The diagnostic list keeps [MaxDiagnostics] (256) entries and counts the
// rest.
//
// Limits a host can set ([Limits]; zero takes the default, a value above the
// ceiling is lowered to it):
//
//	MaxDepth       512        deeper boxes are laid out empty, with a diagnostic
//	MaxBoxes       2,000,000  one container's rebuild stops generating boxes
//	MaxLines       100,000    a block container stops laying out lines
//	MaxTextBytes   8 MiB      an inline formatting context drops further text
//	MaxFloats      4096       floats beyond it no longer avoid each other
//	MaxTreeNodes   2,000,000  [Tree] constructors return [NoNode]
//	MaxTreeDepth   1,048,576  a deeper child is left detached
//	MaxTreeText    32 MiB     a text node past the total is refused
//	MaxLayoutWork  100M       the pass lays out the rest empty, with a diagnostic
//
// Fixed limits:
//
//	viewport side            at most [MaxViewport] (1e9 CSS px)
//	device pixel ratio       [MinDevicePixelRatio] 0.01 to [MaxDevicePixelRatio] 64
//	pages                    [PagedOptions].MaxPages, at most 100,000; the rest of
//	                         the content stays on the last page and the document
//	                         is [PagedDocument.Truncated]
//	grid tracks per axis     10,000; items and lines past it are clamped
//	fonts                    [FontLimits]: 32 MiB input, 64 MiB decoded, 256
//	                         tables; a refused font is a diagnostic
//	font catalog             [MaxFaces] (4096) faces; registering more is refused
//
// Display list (each refused add returns [ErrLimit] and leaves the list as
// it was; painting a page notes the cut as a diagnostic):
//
//	items 1,048,576 ([MaxItems])        open scopes 256 ([MaxScopeDepth])
//	verbs per path 1,048,576            verbs per list 8,388,608
//	glyphs 4,194,304                    source text 8,388,608
//	stops per gradient 1,024            gradients 262,144
//	faces 4,096                         strings 1,048,576
//	filter operations 32                blur radius 4,096 px
//	mask layers 16                      coordinates finite, within +-1e9
//
// The rasterizer (package raster) refuses a surface past 16,384 px a side or
// 64 Mpixels, and layers past its layer budget, with an error matching
// [ErrLimit] ([raster.ErrLimit] is the same value).
package onerender
