package onerender

import "testing"

// A keyframe that sets position-try-fallbacks, here through a var() with a
// fallback, applies while the animation runs: the box takes the area of the
// named @position-try rule (CSS Anchor Positioning 1 section 6, CSS
// Animations 1 section 4).
func TestAnimatedPositionTryFallbacks(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=host><template shadowrootmode=open><style>
@keyframes --anim { from { position-try-fallbacks: var(--none-set, --fallback); } }
@position-try --fallback { position-area: center; }
#anchor { width: 100px; height: 100px; anchor-name: --a; margin-left: 50px }
#anchored { position-anchor: --a; position: absolute; width: 100px; height: 100px; position-area: left center; animation: --anim 1000s step-end; }
</style><div id=anchor></div><div id=anchored></div></template></div></body>`, 800, 600)
	a, b := rectOf(t, p, "anchor"), rectOf(t, p, "anchored")
	if a != b {
		t.Fatalf("anchored = %v, want the anchor's area %v", b, a)
	}
}
