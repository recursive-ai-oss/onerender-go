package onerender

import "testing"

// colLines returns, per column of the first multicol in the page, the tops
// of its lines relative to the column.
func colLines(p *Page) [][]float64 {
	var cols [][]float64
	var walk func(f *Fragment, y float64, col int)
	walk = func(f *Fragment, y float64, col int) {
		for _, c := range f.Children {
			switch c.Kind {
			case FragColumn:
				cols = append(cols, nil)
				walk(c, 0, len(cols)-1)
			case FragLine:
				cols[col] = append(cols[col], y+c.Y)
			default:
				walk(c, y+c.Y, col)
			}
		}
	}
	walk(p.Root(), 0, 0)
	return cols
}

const mcTrimCSS = `body{margin:0;font:40px/2 "Liberation Sans"}` +
	`.mc{columns:3;column-fill:auto;column-gap:0;width:300px;height:290px;orphans:1;widows:1}`

const mcLines = `a<br>b<br>c<br>d<br>e<br>f<br>g<br>h<br>i<br>j<br>`

func counts(cols [][]float64) []int {
	var n []int
	for _, c := range cols {
		n = append(n, len(c))
	}
	return n
}

func TestTextBoxTrimEachColumn(t *testing.T) {
	// CSS Inline 3 section 6.1 with CSS Fragmentation 3: a trimmed multicol
	// container trims the first and last line of every column, and the room
	// that gives back lets a fourth line in where three fit before.
	plain := newTestPage(t, `<style>`+mcTrimCSS+`</style><div class=mc>`+mcLines+`</div>`, 800, 600)
	trim := newTestPage(t, `<style>`+mcTrimCSS+`.mc{text-box-trim:trim-both}</style><div class=mc>`+mcLines+`</div>`, 800, 600)
	pc, tc := colLines(plain), colLines(trim)
	if got := counts(pc); len(got) < 3 || got[0] != 3 || got[1] != 3 {
		t.Fatalf("untrimmed columns hold %v lines, want 3 in each of the first two", got)
	}
	if got := counts(tc); len(got) < 3 || got[0] != 4 || got[1] != 4 || got[2] != 2 {
		t.Fatalf("trimmed columns hold %v lines, want 4, 4, 2", got)
	}
	if tc[0][0] >= 0 || tc[1][0] != tc[0][0] || tc[2][0] != tc[0][0] {
		t.Errorf("first lines at %v %v %v, want one negative offset in every column", tc[0][0], tc[1][0], tc[2][0])
	}
}

func TestTextBoxTrimBlockKeepsItsOwnSide(t *testing.T) {
	// A block with text-box-trim: trim-start trims its first line only; the
	// container's trim-both adds the end side at column breaks, so the
	// columns after the first start untrimmed but still hold four lines.
	p := newTestPage(t, `<style>`+mcTrimCSS+`.mc{text-box-trim:trim-both}.b{text-box-trim:trim-start}</style>`+
		`<div class=mc><div class=b>`+mcLines+`</div></div>`, 800, 600)
	cols := colLines(p)
	if got := counts(cols); len(got) < 3 || got[0] != 4 || got[1] != 3 {
		t.Fatalf("columns hold %v lines, want 4 then 3", got)
	}
	if cols[1][0] != 0 {
		t.Errorf("second column starts at %v, want 0: the block does not trim at a break", cols[1][0])
	}
}

func TestTextBoxTrimCloneTrimsEveryFragment(t *testing.T) {
	// box-decoration-break: clone gives every fragment of the block the trim.
	p := newTestPage(t, `<style>`+mcTrimCSS+`.b{text-box-trim:trim-both;box-decoration-break:clone}</style>`+
		`<div class=mc><div class=b>`+mcLines+`</div></div>`, 800, 600)
	cols := colLines(p)
	if got := counts(cols); len(got) < 3 || got[0] != 4 || got[1] != 4 {
		t.Fatalf("columns hold %v lines, want 4 and 4", got)
	}
	if cols[1][0] >= 0 {
		t.Errorf("second column starts at %v, want it trimmed", cols[1][0])
	}
}

func TestTextBoxTrimColumnsNeedNoBlockAbove(t *testing.T) {
	// Something before the first line in the column keeps the container
	// from trimming it: an empty block counts.
	p := newTestPage(t, `<style>`+mcTrimCSS+`.mc{text-box-trim:trim-start}</style><div class=mc><div></div>`+mcLines+`</div>`, 800, 600)
	cols := colLines(p)
	if cols[0][0] != 0 {
		t.Errorf("first line at %v, want 0", cols[0][0])
	}
	if cols[1][0] >= 0 {
		t.Errorf("second column starts at %v, want it trimmed", cols[1][0])
	}
}
