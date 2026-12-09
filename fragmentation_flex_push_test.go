package onerender

import "testing"

// A wrapping row flex line whose item starts with a block that no break can
// split, and that does not fit what is left of the column, starts the next
// column as a whole; the lines after it follow (CSS Flexbox 1 section 12,
// CSS Fragmentation 3 section 4.4).
func TestFlexRowLineHeldByUnbreakableBlockStartsNextColumn(t *testing.T) {
	box := func(h int) string {
		return `<div style="contain:size;width:10px;height:` + itoa(h) + `px"></div>`
	}
	html := `<!DOCTYPE html><body style="margin:0"><div style="width:100px;height:100px;columns:5;column-gap:0;column-fill:auto;position:relative;background:red">
<div style="display:flex;flex-wrap:wrap">
<div style="width:10px;background:green">` + box(80) + box(30) + `</div>
<div style="width:10px;background:green">` + box(70) + box(40) + `</div>
<div style="width:10px;background:green">` + box(40) + box(80) + `</div>
<div style="width:10px;background:green">` + box(80) + box(30) + `</div>
<div style="width:20px;height:100px;background:green"></div>
<div style="width:20px;height:20px;background:green"></div>
</div>
<div style="position:absolute;width:20px;height:60px;background:green;top:40px;left:20px"></div>
</div></body>`
	if n := greenGaps(t, html, 100, 100); n != 0 {
		t.Errorf("%d pixels of the square are not green", n)
	}
}

// The last fragment of a wrapping row flex container reaches down to its last
// line, which a break pushed on, even when the container's own height has less
// left than that.
func TestFlexRowLastFragmentReachesPushedLine(t *testing.T) {
	html := `<!DOCTYPE html><body style="margin:0"><div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto;position:relative;background:red">
<div style="display:flex;flex-wrap:wrap;height:150px;background:green;align-content:space-between">
<div style="height:50px;width:50px"></div>
<div style="height:10px;width:25px;align-self:center"></div>
<div style="height:50px;width:25px;break-inside:avoid"></div>
<div style="height:25px;width:50px;background:green"></div>
</div>
<div style="position:absolute;height:13px;width:50px;background:green"></div>
<div style="position:absolute;bottom:0;height:13px;width:50px;background:green"></div>
</div></body>`
	if n := greenGaps(t, html, 100, 100); n != 0 {
		t.Errorf("%d pixels of the square are not green", n)
	}
}

// A column flex container with a height of its own that spreads free space
// between its items keeps that height when a break drops the space: it goes on
// through the columns after the break.
func TestFlexSpaceBetweenKeepsHeightAcrossBreak(t *testing.T) {
	html := `<!DOCTYPE html><body style="margin:0"><div style="column-count:4;column-gap:0;column-fill:auto;background:red;width:100px;height:100px">
<div style="background:green;width:100%;height:50px"></div>
<div style="background:green;display:flex;flex-direction:column;height:280px;justify-content:space-between;border:5px solid green">
<div style="contain:size;width:15px;height:40px"></div><div style="contain:size;width:15px;height:40px"></div></div>
<div style="background:green;width:100%;height:60px"></div>
</div></body>`
	if n := greenGaps(t, html, 100, 100); n != 0 {
		t.Errorf("%d pixels of the square are not green", n)
	}
}

// Within one line of a column flex container that breaks on its own, a clean
// break point before content that chains to it by break-before: avoid is cut
// rather than the overflow of a box that sticks out of its parent.
func TestFlexColumnLinePrefersCleanBreakToOverflow(t *testing.T) {
	html := `<!DOCTYPE html><body style="margin:0"><div style="width:100px;height:100px;background:red">
<div style="columns:2;column-fill:auto;gap:0;height:150px">
<div style="display:flex;flex-direction:column;flex-wrap:wrap;height:250px">
<div style="width:50px;height:100px;background:green"></div>
<div style="width:50px;height:25px;background:green"></div>
<div style="break-before:avoid;height:25px"><div style="height:75px;background:green"></div></div>
<div style="break-before:avoid;break-inside:avoid;height:55px"></div>
<div style="height:200px"></div>
</div></div></div></body>`
	if n := greenGaps(t, html, 100, 100); n != 0 {
		t.Errorf("%d pixels of the square are not green", n)
	}
}
