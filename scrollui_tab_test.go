package onerender

import "testing"

// Tab walks a scroll container's controls in tree order: the markers of a
// group placed before it, the container, then its enabled buttons; Enter on
// the focused part activates it (CSS Overflow 5 section 3).
func TestScrollControlsTabOrder(t *testing.T) {
	p := newTestPage(t, scrollUIDoc, 400, 300)
	s := byID(t, p, "s")
	name := func(n NodeID) string {
		switch ps := p.tree.nodes[n].pseudo; {
		case ps == PseudoScrollMarker:
			return "marker"
		case ps.isScrollButton():
			return "button"
		case n == s:
			return "container"
		}
		return "other"
	}
	var got []string
	for _, n := range p.TabOrder() {
		got = append(got, name(n))
	}
	// At the top the block-start button is disabled. Observed in Chrome: each
	// marker is a stop, then the enabled buttons, then the container.
	want := []string{"marker", "marker", "marker", "marker", "marker", "button", "container"}
	if len(got) != len(want) {
		t.Fatalf("tab order %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tab order %v, want %v", got, want)
		}
	}
	// A disabled button takes no focus: scroll to the end and the enabled one
	// changes sides.
	p.ScrollTo(s, 0, 1000)
	p.Layout()
	var after []string
	for _, n := range p.TabOrder() {
		after = append(after, name(n))
	}
	if len(after) != 7 || after[5] != "button" || after[6] != "container" {
		t.Errorf("tab order at the end %v, want five markers, a button, the container", after)
	}
}
