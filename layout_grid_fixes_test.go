package onerender

import "testing"

func TestSubgridNamesLinesByItsAreasUpToItsLastLine(t *testing.T) {
	// CSS Grid 2 section 2: a subgrid's areas name its own lines, and an area
	// that reaches past the subgrid ends at the subgrid's last line, so
	// "a-end" is line 3 here and "a-end / -1" spans the one track between.
	html := func(x string) string {
		return `<style>body{margin:0} i{grid-row:1;width:10px} x{display:block;height:5px}</style>
<div style="display:grid;width:100px"><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i><i></i>
<div style="display:grid;grid:auto/subgrid;grid-template-areas:'. a a a a';grid-column:2/span 2"><x id=x style="grid-column:` + x + `"></x></div></div>`
	}
	got := rectOf(t, newTestPage(t, html("a-end -1"), 800, 600), "x")
	want := rectOf(t, newTestPage(t, html("2 / 3"), 800, 600), "x")
	if got != want {
		t.Errorf("a-end / -1 is %v, want %v", got, want)
	}
}

func TestAutoMinimumOfAnItemIsCappedByAFixedTrackMaximum(t *testing.T) {
	// CSS Grid 2 section 6.6: the automatic minimum size of an item in a
	// minmax(auto, 100px) track cannot exceed the track's maximum, so a
	// 200px-tall item overflows the 100px track instead of growing it.
	p := newTestPage(t, `<style>body{margin:0}.g{display:inline-grid;grid-template:minmax(auto,100px)/100px}</style>
<div class=g id=g><div id=s><div style="height:200px"></div></div></div>`, 800, 600)
	if r := rectOf(t, p, "g"); !near(r.H, 100) {
		t.Errorf("grid height %v, want 100", r.H)
	}
}

func TestJustifySelfLeftIsPhysicalInARightToLeftGrid(t *testing.T) {
	// CSS Box Alignment 3 section 6.1: left aligns to the physical left edge
	// of the alignment container whatever the direction.
	p := newTestPage(t, `<style>body{margin:0}.c{display:grid;direction:rtl;width:100px;grid-template-columns:100px}
.c>div{width:20px;height:5px;justify-self:left}</style><div class=c><div id=x></div></div>`, 800, 600)
	if r := rectOf(t, p, "x"); !near(r.X, 0) {
		t.Errorf("x = %v, want 0", r.X)
	}
}
