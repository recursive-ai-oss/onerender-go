package onerender

import "testing"

// Rows of a set column height keep their grid across spanners: the content
// before a spanner balances inside its row, a spanner that fits in the rest of
// the row follows the content, one that does not starts the next row, and the
// content after it fills the rest of the row it ended in (CSS Multi-column 2
// section 4).
func TestColumnHeightRowsAroundSpanner(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="columns:2;column-height:20px;column-wrap:wrap;gap:10px 0;width:100px">
<div id=a style="height:50px"></div>
<div id=s style="column-span:all;height:10px"></div>
<div id=b style="height:70px"></div></div></body>`, 400, 400)
	// 50px fills a row (20+20) and balances the last 10px as 5+5; the spanner
	// follows at 35, the rest of its row (45 to 50) takes 5px of the next
	// content, and further rows start at 60 and 90.
	wantRect(t, p, "s", 0, 35, 100, 10)
	p = newTestPage(t, `<body style="margin:0"><div style="columns:2;column-height:20px;column-wrap:wrap;gap:10px 0;width:100px">
<div style="height:20px"></div>
<div id=s style="column-span:all;height:25px"></div>
<div id=b style="height:60px"></div></div></body>`, 400, 400)
	// The spanner is taller than what is left of the first row: it starts the
	// second row and reaches across the row gap, so the next row is the one at
	// 60.
	wantRect(t, p, "s", 0, 30, 100, 25)
	r := rectOf(t, p, "b")
	if !near(r.Y, 60) {
		t.Errorf("content after the spanner starts at %v, want 60", r.Y)
	}
}

// The first baseline of a multicol container is that of the first column that
// opens with a line: a column that opens with an empty box does not hide the
// lines that open the column beside it.
func TestMulticolBaselineIsHighestColumnLine(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;line-height:20px"><div style="display:flex;align-items:baseline">
<div id=a style="width:20px;height:60px"><br></div>
<div id=m style="columns:2;column-gap:0;column-fill:auto;width:40px;height:60px"><div style="height:30px;break-inside:avoid"></div><br><br></div>
</div></body>`, 200, 200)
	// Column one holds the 30px box and then a line; column two starts with a
	// line. The lines at the top of column two decide, so both items sit at 0.
	ra, rm := rectOf(t, p, "a"), rectOf(t, p, "m")
	if !near(ra.Y, rm.Y) {
		t.Errorf("baseline alignment moved the items apart: a at %v, m at %v", ra.Y, rm.Y)
	}
}

// A nested container filled in order takes the room its outer column leaves
// when its content needs more than that room, and a box that cannot break
// and is taller than its column but fits the next row starts that row.
func TestNestedFillAutoTakesTheRoomLeft(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="columns:2;column-fill:auto;column-gap:0;width:100px;height:140px">
<div style="height:50px"></div>
<div id=n style="columns:2;column-fill:auto;column-gap:0">
<div style="height:50px"></div><div id=b style="height:100px;break-inside:avoid"></div></div>
</div></body>`, 400, 400)
	if r := p.Rects(byID(t, p, "n")); len(r) < 1 || !near(r[0].H, 90) {
		t.Errorf("nested container is %v, want 90px tall where the outer column leaves that", r)
	}
	// The unbreakable 100px box starts the next outer column whole.
	rs := p.Rects(byID(t, p, "b"))
	if len(rs) != 1 || !near(rs[0].Y, 0) || !near(rs[0].H, 100) {
		t.Errorf("unbreakable box fragments = %v, want one 100px box at the top of the second outer column", rs)
	}
}

// An embed whose type is a document type keeps the size its attributes give
// it even without a source.
func TestEmbedWithDocumentTypeHasABox(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><embed id=e style="display:block" type="text/xml" width=20 height=20></body>`, 200, 200)
	wantRect(t, p, "e", 0, 0, 20, 20)
}
