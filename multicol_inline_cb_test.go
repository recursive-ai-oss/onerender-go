package onerender

import "testing"

const splitInlineColumns = `<!DOCTYPE html>
<style>
body{margin:8px}
.c{font:20px/1 Ahem;border:5px solid gold;inline-size:16em;block-size:3em;columns:2;column-fill:auto;column-gap:0}
.rel{position:relative}
.block{inline-size:8em;block-size:1em;background:black}
.cb{position:absolute;inset:0;background:green}
</style>
<div class="c" id=c>
  XX
  <span class="rel" id=r>
    XXXX<br>
    <div class="block" id=b></div>
    XXXXX<br>
    XXXXXXXX<br>
    XXXXX<br>
    XXXXX
    <div class="cb" id=a></div>
  </span>
</div>`

// The lines of an inline box split around a block are one paragraph: the
// anonymous blocks around the block count their lines together for orphans, so
// the first column keeps the line after the block.
func TestSplitInlineLinesShareOrphans(t *testing.T) {
	p := newTestPage(t, splitInlineColumns, 800, 600)
	rs := p.Rects(byID(t, p, "r"))
	var inFirst int
	for _, r := range rs {
		if r.X < 173 && r.Y >= 13 {
			inFirst++
		}
	}
	if inFirst != 3 {
		t.Errorf("first column holds %d pieces of the inline box, want 3 (%v)", inFirst, rs)
	}
}

// An absolutely positioned box whose containing block is an inline box split
// across columns has one containing block per column: the span from the left
// of the first piece to the right of the last, measured from each column's
// edge, over the lines the box has in that column.
func TestInlineContainingBlockPerColumn(t *testing.T) {
	p := newTestPage(t, splitInlineColumns, 800, 600)
	rs := p.Rects(byID(t, p, "a"))
	want := []Rect{{73, 13, 40, 60}, {233, 13, 40, 60}}
	if len(rs) != len(want) {
		t.Fatalf("rects %v, want %v", rs, want)
	}
	for i := range want {
		if !near(rs[i].X, want[i].X) || !near(rs[i].Y, want[i].Y) || !near(rs[i].W, want[i].W) || !near(rs[i].H, want[i].H) {
			t.Errorf("rect %d = %v, want %v", i, rs[i], want[i])
		}
	}
}
