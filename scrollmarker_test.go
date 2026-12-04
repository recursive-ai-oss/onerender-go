package onerender

import (
	"testing"
)

// incMarkers are declarations that make scroll containers with marker groups
// before or after them (CSS Overflow 5 section 4); the property test draws
// them on top of the usual ones.
var incMarkers = []string{
	"overflow:auto;scroll-marker-group:before", "overflow:scroll;scroll-marker-group:after;height:40px",
	"scroll-marker-group:none", "overflow:hidden;scroll-marker-group:before", "display:none", "display:inline-block",
}

const incSheetMarkers = `.c0::scroll-marker{content:"o";display:inline-block;width:5px;height:5px;background:#00f}` +
	`.c1::scroll-marker{content:"";display:inline-block;width:7px;height:3px}.c2::scroll-marker-group{display:block;border:1px solid;padding:2px}` +
	`.c3::scroll-marker{content:none}.c4::scroll-marker{content:"x"}`

// Edits anywhere under a scroll container reach its marker group, and an
// edited document lays out like a fresh load of it.
func TestIncrementalScrollMarkers(t *testing.T) {
	incrementalMode(t, 7500, true, incMode{extra: incMarkers, sheet: incSheetMarkers})
}

// The group sits beside its container and holds the markers of the elements
// below it, in document order.
func TestScrollMarkerGroupBesidesContainer(t *testing.T) {
	p := newTestPage(t, `<style>
#s{overflow:scroll;scroll-marker-group:before;width:200px;height:50px}
#s::scroll-marker-group{display:block;height:20px}
#s div::scroll-marker{content:"";display:inline-block;width:10px;height:10px}
</style><body style="margin:0"><p id=a>a</p><div id=s><div></div><div><div></div></div></div><p id=b>b</p>`, 400, 300)
	tr := p.Tree()
	s := byID(t, p, "s")
	g := tr.PseudoNode(s, PseudoScrollMarkerGroup)
	if g == NoNode {
		t.Fatal("no scroll marker group")
	}
	if tr.nodes[g].next != s || tr.nodes[g].parent != tr.nodes[s].parent {
		t.Error("the group is not the container's previous sibling")
	}
	n := 0
	for c := tr.nodes[g].first; c != NoNode; c = tr.nodes[c].next {
		n++
	}
	if n != 3 {
		t.Errorf("the group holds %d markers, want 3", n)
	}
	gr, _ := p.BoundingClientRect(g)
	sr, _ := p.BoundingClientRect(s)
	if gr.H != 20 || gr.Y+gr.H > sr.Y {
		t.Errorf("group %v, container %v: the group does not end above the container", gr, sr)
	}
}
