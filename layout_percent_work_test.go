package onerender

import (
	"strings"
	"testing"
)

// TestNestedPercentHeightWork checks that nesting flex and grid containers
// with percentage heights costs layout work in step with the number of boxes:
// twice the depth is about twice the box layouts. A box is asked for with its
// containing block's height unknown and known, and at its own height and a
// given one, and every answer asked for again must still be there.
func TestNestedPercentHeightWork(t *testing.T) {
	const (
		flexCol  = "display:flex;flex-direction:column;"
		flexRow  = "display:flex;"
		grid     = "display:grid;"
		minFull  = "min-height:100%"
		full     = "height:100%"
		minShare = "min-height:50%"
	)
	for _, tc := range []struct {
		name  string
		opens []string // used in turn, level by level
	}{
		{"flex-column min-height", []string{flexCol + minFull}},
		{"flex-row min-height", []string{flexRow + minFull}},
		{"flex-column height", []string{flexCol + full}},
		{"flex-row height", []string{flexRow + full}},
		{"grid min-height", []string{grid + minFull}},
		{"grid height", []string{grid + full}},
		{"grid rows", []string{grid + "grid-template-rows:100%;" + full}},
		{"flex-column percent gap", []string{flexCol + "row-gap:5%;" + full}},
		{"column and row", []string{flexCol + minFull, flexRow + minShare}},
		{"column and grid", []string{flexCol + full, grid + minFull}},
		{"grid and block", []string{grid + full, "display:block;" + full}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			layouts := func(depth int) int {
				var sb strings.Builder
				sb.WriteString("<!DOCTYPE html><body>")
				for i := range depth {
					sb.WriteString(`<div style="` + tc.opens[i%len(tc.opens)] + `">`)
				}
				sb.WriteString("x" + strings.Repeat("</div>", depth))
				return newTestPage(t, sb.String(), 800, 600).work
			}
			// Small depths first, so that doubling work fails at once instead
			// of running for hours.
			for _, depth := range []int{6, 10, 20} {
				shallow, deep := layouts(depth), layouts(2*depth)
				if deep > 2*shallow+shallow/4 || deep > 16*(2*depth+3) {
					t.Fatalf("%d levels took %d box layouts and %d levels %d", depth, shallow, 2*depth, deep)
				}
			}
		})
	}
}

// TestKeptLayoutsAcrossResizes checks that a box laid out at one width after
// another, as while a window is dragged, keeps no more layouts than one pass
// asks it for.
func TestKeptLayoutsAcrossResizes(t *testing.T) {
	p := newTestPage(t, "<!DOCTYPE html><body>"+strings.Repeat(`<div style="display:flex;flex-direction:column"><div style="display:flex">`, 4)+
		"some words"+strings.Repeat("</div></div>", 4), 800, 600)
	most := func() (n int) {
		stack := []*Box{p.rootBox}
		for len(stack) > 0 {
			b := stack[len(stack)-1]
			stack = append(stack[:len(stack)-1], b.Children...)
			kept := 0
			for ca := b.cache; ca != nil; ca = b.cacheAfter(ca) {
				kept++
			}
			n = max(n, kept)
		}
		return n
	}
	for i := range 20 {
		p.SetViewport(float64(800-10*i), 600)
		p.Layout()
	}
	if n := most(); n > 2 {
		t.Errorf("a box keeps %d layouts after 20 resizes, want at most 2", n)
	}
}
