package onerender

import "testing"

// A subgrid nested in a subgrid of a grid-lanes container may land in any
// track, so every track has room for the edge space of the innermost level:
// the padding of each level up to the edge on one side, and the padding plus
// half a gap on the side that has a sibling track (CSS Grid 3 section 3.2).
func TestLanesNestedSubgridEdgeSpaceFillsEveryTrack(t *testing.T) {
	p := gridPage(t, `<style>.s{display:grid;grid-template:auto/subgrid;padding:0 3px 0 7px}</style>`+
		`<div id=l style="display:inline-grid-lanes;grid-template-columns:repeat(4,auto)">`+
		`<div class=s style="grid-column:span 4;gap:0 10px">`+
		`<div class=s style="grid-column:span 2"><div class=s></div><div class=s></div><div class=s></div></div>`+
		`<div class=s style="grid-column:span 2"><div class=s></div><div class=s></div></div>`+
		`</div></div>`, 800)
	// 7+7+7 at the start, 3 and half the 10px gap at the end: 29 per track.
	wantRect(t, p, "l", 0, 15, 116, 0)
}

// An innermost subgrid that spans several tracks asks for its larger side
// only, in every track it could land on.
func TestLanesNestedSubgridSpanningLeafAsksLargerSide(t *testing.T) {
	p := gridPage(t, `<style>.s{display:grid;grid-template:auto/subgrid;padding:0 7px 0 13px}</style>`+
		`<div id=l style="display:inline-grid-lanes;grid-template-columns:repeat(5,auto)">`+
		`<div class=s style="grid-column:span 5"><div class=s style="grid-column:span 5"></div></div></div>`, 800)
	// Both levels reach each edge: 13+13 and 7+7; the larger, 26, fills each track.
	wantRect(t, p, "l", 0, 15, 130, 0)
}

// In a right-to-left container whose lanes run against the inline direction,
// the overflow lies on the right and the scroll range starts at the left
// edge, and reversed tracks that do not fit start at the left edge too.
func TestLanesRTLReverseOverflowScrollsFromLeft(t *testing.T) {
	p := gridPage(t, `<div id=s style="display:grid-lanes;direction:rtl;overflow:auto;width:100px;height:100px;flow-tolerance:0;`+
		`grid-template-columns:40px 40px 40px;grid-lanes-direction:column track-reverse">`+
		`<div id=a style="width:40px;height:30px"></div><div id=b style="width:40px;height:30px"></div><div id=c style="width:40px;height:30px"></div></div>`, 800)
	// The first item takes the last track, which lies at the left edge.
	wantRect(t, p, "a", 0, 0, 40, 30)
	m, ok := p.ScrollMetrics(byID(t, p, "s"))
	if !ok || m.MinScrollLeft != 0 || m.MaxScrollLeft != 20 {
		t.Fatalf("scroll range = [%v, %v], want [0, 20]", m.MinScrollLeft, m.MaxScrollLeft)
	}
	p = gridPage(t, `<div id=s style="display:grid-lanes;direction:rtl;overflow:auto;width:100px;height:100px;grid-lanes-direction:row fill-reverse;`+
		`grid-template-rows:40px 40px"><div style="width:60px;height:30px"></div><div style="width:60px;height:30px"></div>`+
		`<div style="width:60px;height:30px"></div><div style="width:60px;height:30px"></div></div>`, 800)
	m, ok = p.ScrollMetrics(byID(t, p, "s"))
	if !ok || m.MinScrollLeft != 0 || m.MaxScrollLeft != 20 {
		t.Fatalf("fill-reverse scroll range = [%v, %v], want [0, 20]", m.MinScrollLeft, m.MaxScrollLeft)
	}
}
