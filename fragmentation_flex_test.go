package onerender

import "testing"

// greenGaps paints a page and returns how many of the pixels of the w by h
// square at the origin no green rectangle of the display list covers.
func greenGaps(t *testing.T, html string, w, h int) int {
	t.Helper()
	p := newTestPage(t, html, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	covered := make([]bool, w*h)
	for _, it := range l.Items() {
		c := it.Paint.Color
		if !(c.R == 0 && c.G > 0.4 && c.G < 0.6 && c.B == 0) {
			continue
		}
		for y := int(it.Rect.Y); y < int(it.Rect.Y+it.Rect.H) && y < h; y++ {
			for x := int(it.Rect.X); x < int(it.Rect.X+it.Rect.W) && x < w; x++ {
				if x >= 0 && y >= 0 {
					covered[y*w+x] = true
				}
			}
		}
	}
	n := 0
	for _, c := range covered {
		if !c {
			n++
		}
	}
	return n
}

// The items of a row flex line break each at their own place: an item whose
// next block does not fit moves it to the next column, and the line grows by
// what the other item's break left unused (CSS Flexbox 1 section 12).
func TestFlexRowItemsBreakIndependently(t *testing.T) {
	page := func(extra string) string {
		return `<!DOCTYPE html><body style="margin:0"><div style="width:100px;height:100px;columns:5;column-gap:0;column-fill:auto;position:relative;background:red">
<div style="position:absolute;top:40px;left:20px;width:20px;height:60px;background:green"></div>` + extra + `</div></body>`
	}
	box := func(h int) string {
		return `<div style="contain:size;width:10px;height:` + itoa(h) + `px"></div>`
	}
	flex := `<div style="display:flex;flex-wrap:wrap"><div style="width:10px;background:green">` + box(80) + box(30) + `</div><div style="width:10px;background:green">` + box(70) + box(40) + `</div><div style="width:20px;height:100px;background:green;break-inside:avoid"></div><div style="width:20px;height:200px;background:green"></div></div>`
	if n := greenGaps(t, page(flex), 100, 100); n != 0 {
		t.Errorf("%d pixels of the square are not green", n)
	}
}

// A block that hangs out below its parent and fits the column it starts in
// is not drawn again in the next column when a break above its end moves the
// content after the parent (CSS Fragmentation 3 section 4.1, overflow).
func TestHangingBlockIsNotRepeated(t *testing.T) {
	html := `<!DOCTYPE html><body style="margin:0"><div style="column-count:2;height:100px;width:100px;column-gap:0;column-fill:auto;background:red;position:relative">
<div style="display:flex;position:relative">
<div style="margin-bottom:40px;background:green"><div style="height:50px;width:25px"><div style="height:100px;width:25px"></div></div><div style="height:60px;width:25px;break-inside:avoid"></div></div>
<div style="width:25px;background:green"></div>
<div style="position:absolute;height:40px;width:50%;top:60px;left:50px;background:green"></div>
</div></div></body>`
	if n := greenGaps(t, html, 100, 100); n != 0 {
		t.Errorf("%d pixels of the square are not green", n)
	}
}

// A box that clips its overflow and has no piece in a column clips nothing
// there: the positioned boxes inside it that reach the column are drawn whole
// (CSS Overflow 3 section 3; CSS Position 3 section 3.4).
func TestClippingBoxWithoutPieceClipsNothing(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px;background:red">
<div style="height:120px;background:green"></div>
<div style="overflow-y:clip;position:relative;height:50px;background:green"><div style="position:absolute;top:-50px;width:100%;height:10000px"><div style="margin-left:100%;width:100%;height:30px;background:green"></div></div></div>
</div></body>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, it := range l.Items() {
		if it.Kind == ItemPushClipRect && (it.Rect.W <= 0 || it.Rect.H <= 0) {
			t.Errorf("an empty clip %v hides what the box holds in a column it has no piece in", it.Rect)
		}
	}
}

// A box that sits at the end of its grid area keeps its distance from the
// end of the container across a column break that grows the row (CSS Grid 2
// section 9).
func TestGridAbsAtAreaEndAcrossBreak(t *testing.T) {
	html := `<!DOCTYPE html><body style="margin:0"><div style="columns:2;height:100px;width:100px;column-gap:0;column-fill:auto;background:red">
<div style="position:relative;display:grid;grid-template-rows:50px auto">
<div style="position:absolute;background:green;width:50px;height:100px"></div>
<div style="grid-row-start:2"><div style="break-inside:avoid;height:40px"></div><div style="break-inside:avoid;height:40px"></div></div>
<div style="grid-row-start:2;position:absolute;width:50px;height:40px;background:green;align-self:end"></div>
<div style="position:absolute;background:green;width:50px;height:60px;bottom:-60px"></div>
</div></div></body>`
	if n := greenGaps(t, html, 100, 100); n != 0 {
		t.Errorf("%d pixels of the square are not green", n)
	}
}

// A box placed in a grid area keeps its offset from the area, which a break
// before the row moves down along with the row (CSS Grid 2 section 9).
func TestGridAbsInAreaFollowsRowAcrossBreak(t *testing.T) {
	html := `<!DOCTYPE html><body style="margin:0"><div style="width:100px;column-fill:auto;height:100px;columns:2;column-gap:0">
<div style="display:grid;position:relative;grid-template:auto 30px / auto;background:red">
<div style="background:green"><div style="height:70px;break-inside:avoid"></div><div style="height:70px;break-inside:avoid"></div></div>
<div style="position:absolute;top:0;left:0;width:50px;height:30px;grid-row-start:2;background:green"></div>
</div></div></body>`
	if n := greenGaps(t, html, 100, 100); n != 0 {
		t.Errorf("%d pixels of the square are not green", n)
	}
}
