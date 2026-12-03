// Package accessibility reports the facts about a laid-out page that an
// accessibility checker reads: where every box is, where each line of text
// sits, in what order boxes paint, which colour lies behind a piece of text,
// computed style values, form control state and generated content.
//
// The facts have the shape of a browser's DOM snapshot
// (Chromium's DOMSnapshot.captureSnapshot with paint order, DOM rectangles,
// blended background colours and text colour opacities): a flat list of
// nodes in document order, pseudo-elements included, each with the facts that
// apply to it. A checker written against such snapshots can read them from
// here without changing its rules.
//
// The package builds on the public API of package onerender only: the
// fragment geometry, the display list, and resolved style values. The happy
// path is one call, [FromPage], on a page that has been loaded. [FromLayout]
// takes a display list the host painted itself.
//
// # Concurrency
//
// The functions lay out and paint the page they are given, so a page must not
// be used by another goroutine meanwhile (a [onerender.Page] is not safe for
// concurrent use). A [Facts] value is immutable once returned and may be read
// from many goroutines.
package accessibility
