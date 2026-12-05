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

func TestCenteredVerticalAbsoluteBoxUsesRoomOnBothSides(t *testing.T) {
	// A box in a vertical writing mode, centred on its static position in a
	// row flex container, has the room on both sides of the centre as its
	// inline size, and the measuring passes of the container leave no copies
	// of it behind.
	p := newTestPage(t, `<style>body{margin:0}#cb{position:relative;width:100px;height:100px;display:flex;flex-direction:column}
#cb>div{flex-grow:1}#f{display:flex;align-items:center}
span{display:inline-block;inline-size:50px;block-size:10px}</style>
<div id=cb><div id=f style="margin:10px;width:100px"><div id=a style="position:absolute;left:0;width:100px;writing-mode:vertical-rl"><span></span> <span></span></div></div><div style="width:100px"></div></div>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 100, 60)
}

func TestGridItemPercentageMinimumContributionIsZero(t *testing.T) {
	// CSS Grid 2 section 6.6: an item whose size is a percentage or auto
	// contributes its explicit minimum size to an auto track, and a
	// percentage of the unknown area is zero, in both axes and for a box of
	// another writing mode. The auto tracks then take only the free space of
	// the 10px container: 1px wide and 4px tall.
	for _, mode := range []string{"", "writing-mode:vertical-rl;"} {
		p := newTestPage(t, `<style>body{margin:0}.g{display:grid;height:10px;width:10px;grid:1px auto 2px 3px/3px auto 4px 2px;place-items:start}
.i{`+mode+`grid-area:2/2/span 2/span 2;min-height:100%;min-width:100%;height:100%;width:100%}.c{height:30px;width:30px}</style>
<div class=g><div class=i id=i><div class=c></div></div></div>`, 800, 600)
		wantRect(t, p, "i", 3, 1, 5, 6)
	}
}

func TestOrthogonalItemPercentageInlineSizeIsAutoInAnUnknownArea(t *testing.T) {
	// CSS Sizing 3 section 5.2.1: the height of a vertical box in a grid
	// area whose height is not yet known is a cyclic percentage and acts as
	// auto, so the box takes its content's height.
	p := newTestPage(t, `<style>body{margin:0}.g{display:grid;height:10px;width:10px;grid:1px auto 2px 3px/3px auto 4px 2px;place-items:start}
.i{writing-mode:vertical-rl;grid-area:2/2/span 2/span 2;height:100%;width:100%}.c{height:30px;width:30px}</style>
<div class=g><div class=i id=i><div class=c></div></div></div>`, 800, 600)
	wantRect(t, p, "i", 3, 1, 30, 30)
}
