package onerender

import "testing"

func TestSubgridInheritsLineNamesOfItsParent(t *testing.T) {
	// CSS Grid 2 section 9: a subgrid's lines also carry the names of the
	// parent lines they coincide with.
	p := gridPage(t, `<div style="display:grid;width:100px;grid-template-columns:10px [a] 20px 30px 40px">`+
		`<div style="display:grid;grid-column:2/span 3;grid-template-columns:subgrid"><i id=x style="grid-column:a;height:5px"></i></div></div>`, 800)
	// Line "a" is the parent's second line, the subgrid's first.
	wantRect(t, p, "x", 10, 0, 20, 5)
}

func TestSubgridIgnoresSizesInTheAxisItShares(t *testing.T) {
	// CSS Grid 2 section 9: a subgrid always stretches in its subgridded axes.
	p := gridPage(t, `<div style="display:grid;grid-template:100px/100px;width:100px">`+
		`<div id=s style="display:grid;grid-template-rows:subgrid;height:50px;max-height:20px"></div></div>`, 800)
	wantRect(t, p, "s", 0, 0, 100, 100)
}

func TestRelativeOffsetPercentageFollowsAStretchedItem(t *testing.T) {
	// The grid item is stretched to its area, so a percentage offset of its
	// child resolves against that height even though measuring saw none.
	p := gridPage(t, `<div style="display:grid;width:100px;height:100px"><div><div id=r style="position:relative;height:10px;top:-100%"></div></div></div>`, 800)
	wantRect(t, p, "r", 0, -100, 100, 10)
}

func TestAutoMarginsOfAnOverflowingGridItemAreZero(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:100px;height:100px;grid-template:0/0"><div id=a style="width:100px;height:100px;margin-left:auto;margin-top:auto"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 100)
}

func TestGridWithARatioIsAsHighAsItsTracks(t *testing.T) {
	// CSS Sizing 4 section 5.1: the automatic minimum height of a box with an
	// aspect ratio is its content height, so the tracks are not squeezed.
	p := gridPage(t, `<div id=g style="display:grid;width:100px;aspect-ratio:2;max-width:50px;align-content:center"><div id=a style="width:100px;height:100px"></div></div>`, 800)
	wantRect(t, p, "g", 0, 0, 50, 100)
	wantRect(t, p, "a", 0, 0, 100, 100)
}
