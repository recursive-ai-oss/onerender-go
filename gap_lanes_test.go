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

func TestLanesDebug(t *testing.T) {
	c, r := lanesRects(t, `grid-template-columns:repeat(2,80px);gap:20px;column-rule:8px solid red;row-rule:12px solid blue;column-rule-break:intersection;column-rule-inset-junction-end:overlap-join;row-rule-inset-junction-start:overlap-join;row-rule-inset-junction-end:overlap-join;rule-overlap:column-over-row`,
		`<div style="grid-column:1;height:60px"></div><div style="grid-column:2;height:60px"></div><div style="grid-column:1/-1"></div>`)
	t.Log(c, r)
}
