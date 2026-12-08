package onerender

import (
	"fmt"
	"testing"
)

// lanesRects renders a grid lanes page and returns the gap rules painted in
// red (column rules) and blue (row rules), as "x y w h" strings.
func lanesRects(t *testing.T, css, body string) (cols, rows []string) {
	t.Helper()
	src := `<style>body{margin:0}.l{display:grid-lanes;width:max-content;` + css + `}.l>div{background:#ccc}</style><div class=l>` + body + `</div>`
	red, blue := Color{1, 0, 0, 1}, Color{0, 0, 1, 1}
	for _, r := range gapRects(t, src, red) {
		cols = append(cols, fmt.Sprintf("%g %g %g %g", r.X, r.Y, r.W, r.H))
	}
	for _, r := range gapRects(t, src, blue) {
		rows = append(rows, fmt.Sprintf("%g %g %g %g", r.X, r.Y, r.W, r.H))
	}
	return
}

func sameStrings(t *testing.T, what string, got, want []string) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

// The first row of columns below a spanner is what the column height leaves
// after the rows and spanners above it, however thin; the rows after it are as
// tall as the column height (CSS Multi-column 2 section 4).
func TestMulticolRowsBelowSpannerStartInTheColumnHeight(t *testing.T) {
	src := `<style>body{margin:0}.c{width:200px;height:200px;column-height:60px;column-gap:10px;row-gap:10px;column-wrap:wrap;column-width:60px;column-count:3;column-fill:auto;
column-rule:10px solid red;row-rule:10px solid blue}p{height:60px;margin:0}h2{column-span:all;margin:0;height:18px}</style>
<div class=c><p></p><p></p><h2></h2><p></p><p></p><p></p><p></p><p></p><p></p></div>`
	var got []string
	for _, r := range gapRects(t, src, Color{1, 0, 0, 1}) {
		got = append(got, fmt.Sprintf("%g %g %g %g", r.X, r.Y, r.W, r.H))
	}
	want := []string{"60 0 10 40", "130 0 10 40", "60 58 10 2", "60 70 10 60", "60 140 10 60", "130 58 10 2", "130 70 10 60", "130 140 10 60"}
	sameStrings(t, "column rules", got, want)
}

// Rows that column-wrap makes inside an outer column stay in it while it has
// room: the row boundary is a place to break, not a page end.
func TestWrappedRowsStayInTheOuterColumn(t *testing.T) {
	src := `<style>body{margin:0}.o{column-count:2;column-gap:10px;column-rule:10px solid blue;width:210px;height:50px}
.n{column-count:2;column-gap:10px;width:100px;column-rule:10px solid red;row-gap:10px;row-rule:10px solid purple;column-wrap:wrap;column-fill:auto;column-height:20px}
.c1{width:100px;height:50px}.nc{width:45px;height:20px}</style>
<div class=o><div class=c1></div><div><div class=n><div class=nc></div><div class=nc></div><div class=nc></div><div class=nc></div></div></div></div>`
	var got []string
	for _, r := range gapRects(t, src, Color{1, 0, 0, 1}) {
		got = append(got, fmt.Sprintf("%g %g %g %g", r.X, r.Y, r.W, r.H))
	}
	sameStrings(t, "inner column rules", got, []string{"155 0 10 20", "155 30 10 20"})
}

// Column rules of a grid lanes container run the whole stacking range between
// two lanes; the gaps between the items of a lane carry row rules the width of
// that lane, each counted in its lane (CSS Gap Decorations 1 section 3).
func TestLanesRulesPerLaneAndContinuousBetweenLanes(t *testing.T) {
	cols, rows := lanesRects(t, `grid-template-columns:repeat(2,60px);gap:10px;column-rule:4px solid red;row-rule:4px solid blue`,
		`<div style="height:30px"></div><div style="height:50px"></div><div style="height:30px"></div><div style="height:20px"></div>`)
	// lane 1: 30, 30 (starting at 40); lane 2: 50, 20 (starting at 60)
	sameStrings(t, "column rules", cols, []string{"63 0 4 80"})
	sameStrings(t, "row rules", rows, []string{"0 33 60 4", "70 53 60 4"})
}

// A spanning item ends the column rule from the gap above it to the next item
// in either lane, or to the gap below it when there is none.
func TestLanesSpannerBreaksTheColumnRule(t *testing.T) {
	cols, _ := lanesRects(t, `grid-template-columns:repeat(3,80px);gap:20px;column-rule:4px solid red;rule-break:normal`,
		`<div style="grid-column:1;height:60px"></div><div style="grid-column:1/-1;height:60px"></div><div style="grid-column:1;height:60px"></div>`)
	sameStrings(t, "column rules", cols, []string{"88 0 4 60", "88 160 4 60", "188 0 4 60", "188 160 4 60"})
}

// rule-visibility-items: between judges a segment as a whole; a lane stays
// occupied past its last item to the end of the range, but a lane holding no
// item shows nothing beside it.
func TestLanesBetweenVisibility(t *testing.T) {
	cols, _ := lanesRects(t, `grid-template-columns:repeat(3,60px);gap:20px;column-rule:4px solid red;column-rule-visibility-items:between`,
		`<div style="grid-column:1;height:40px"></div><div style="grid-column:1;height:40px"></div><div style="grid-column:2;height:30px"></div>`)
	sameStrings(t, "column rules", cols, []string{"68 0 4 100"})
}

// Counting the gutters between lanes starts at the last lane with
// track-reverse.
func TestLanesTrackReverseCountsGuttersFromTheEnd(t *testing.T) {
	src := `<style>body{margin:0}.l{display:grid-lanes;grid-lanes-direction:column track-reverse;grid-template-columns:repeat(3,60px);gap:10px;width:max-content;column-rule-style:solid;column-rule-width:4px;column-rule-color:red,blue}</style>
<div class=l><div style="grid-column:1;height:20px"></div><div style="grid-column:2;height:20px"></div><div style="grid-column:3;height:20px"></div></div>`
	red := gapRects(t, src, Color{1, 0, 0, 1})
	blue := gapRects(t, src, Color{0, 0, 1, 1})
	if len(red) != 1 || len(blue) != 1 || red[0].X != 133 || blue[0].X != 63 {
		t.Errorf("red %v blue %v: want red at 133 and blue at 63", red, blue)
	}
}
