package onerender

import "testing"

// A consumer reads the id of the SVG filter element a filter: url(#id) names
// straight from the display list.
func TestDisplayListFilterElementID(t *testing.T) {
	_, l := paintPage(t, `<div style="width:40px;height:40px;background:#08f;filter:url(#soften)"></div><div style="width:40px;height:40px;filter:blur(2px)"></div><svg width=0 height=0><filter id=soften><feGaussianBlur stdDeviation=2 /></filter></svg>`)
	var ids []string
	filters := 0
	for i := 0; i < l.Len(); i++ {
		if l.Items()[i].Kind != ItemPushFilter {
			continue
		}
		filters++
		if id, ok := l.FilterElementID(i); ok {
			ids = append(ids, id)
		}
	}
	if filters != 2 || len(ids) != 1 || ids[0] != "soften" {
		t.Errorf("%d filter scopes, element ids %q; want 2 and [soften] (the blur() step names no element)", filters, ids)
	}
	if _, ok := l.FilterElementID(-1); ok {
		t.Error("an index outside the list has a filter element")
	}
}
