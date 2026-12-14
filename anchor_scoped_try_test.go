package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// The name in position-try-fallbacks is tree-scoped: an element inside a
// shadow tree finds that tree's @position-try rule before one of the same
// name in the document, and an element of the document never sees a rule of
// a shadow tree, whichever comes first in source order (CSS Anchor
// Positioning 1 section 5.1, CSS Scoping 1 section 3.5).
func TestPositionTryNameIsTreeScoped(t *testing.T) {
	// The base position-area is too narrow for the 100px box, so the
	// fallback named f applies: "center" lies on the anchor, "right center"
	// right of it.
	const boxes = `#anchor { width: 100px; height: 100px; anchor-name: --a; margin-left: 50px }
#anchored { position-anchor: --a; position: absolute; width: 100px; height: 100px; position-area: left center; position-try-fallbacks: --f }`
	shadow := fmt.Sprintf(`<template shadowrootmode=open><style>@position-try --f { position-area: center } %s</style><div id=sanchor></div><div id=sanchored></div></template>`, boxes)
	shadow = replaceIDs(shadow)
	doc := fmt.Sprintf(`<style>@position-try --f { position-area: right center } %s</style><div id=anchor></div><div id=anchored></div>`, boxes)
	for _, order := range []string{"document first", "shadow first"} {
		var src string
		if order == "document first" {
			src = `<body style="margin:0">` + doc + `<div id=host>` + shadow + `</div></body>`
		} else {
			src = `<body style="margin:0"><div id=host>` + shadow + `</div>` + doc + `</body>`
		}
		p := newTestPage(t, src, 800, 600)
		// Inside the shadow tree the rule of that tree applies: the box sits
		// on its anchor.
		if a, b := rectOf(t, p, "sanchor"), rectOf(t, p, "sanchored"); a != b {
			t.Errorf("%s: shadow box = %v, want the anchor's area %v", order, b, a)
		}
		// In the document the document's rule applies: the box lies to the
		// right of its anchor.
		a, b := rectOf(t, p, "anchor"), rectOf(t, p, "anchored")
		if b.X != a.X+a.W {
			t.Errorf("%s: document box at x=%v, want right of the anchor at %v", order, b.X, a.X+a.W)
		}
	}
}

// replaceIDs renames the shadow tree's boxes so that their ids differ from
// the document's.
func replaceIDs(s string) string {
	return strings.NewReplacer("#anchored", "#sanchored", "#anchor ", "#sanchor ", "--a", "--sa").Replace(s)
}
