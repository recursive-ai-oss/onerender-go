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
