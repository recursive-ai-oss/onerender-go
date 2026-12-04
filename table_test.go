package onerender

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Cells hold fixed-size blocks so the geometry does not depend on fonts.
const tblCSS = `<style>body{margin:0} td{padding:0} div.c{width:30px;height:20px}</style>`

func TestTableSeparateBorders(t *testing.T) {
	p := newTestPage(t, tblCSS+`<table id=t style="border-spacing:4px;border:2px solid">
<tr id=r1><td id=a><div class=c></div></td><td id=b><div class=c style="height:30px"></div></td></tr>
<tr id=r2><td id=c colspan=2><div class=c style="width:100px"></div></td></tr></table>`, 800, 600)
	// The spanning cell is 100 wide; the 36px the two columns lack is shared
	// in proportion to their max-content widths.
	wantRect(t, p, "t", 0, 0, 2+4+48+4+48+4+2, 2+4+30+4+20+4+2)
	wantRect(t, p, "a", 6, 6, 48, 30)
	wantRect(t, p, "b", 58, 6, 48, 30)
	wantRect(t, p, "r1", 6, 6, 100, 30)
	wantRect(t, p, "c", 6, 40, 100, 20)
}

func TestTableAnonymousBoxes(t *testing.T) {
	// Cells without a row, text between rows, and a row group without a
	// table all get anonymous parents (CSS 2.2 section 17.2.1).
	p := newTestPage(t, tblCSS+`<div id=x style="display:table-cell"><div class=c></div></div>
<div id=y style="display:table-cell"><div class=c></div></div>
<div style="display:table-row-group;border-spacing:0"><span id=z style="display:table-cell"><div class=c></div></span></div>`, 800, 600)
	rx, ry := rectOf(t, p, "x"), rectOf(t, p, "y")
	if !near(rx.W, 30) || !near(ry.X, rx.X+rx.W) || !near(rx.H, 20) {
		t.Errorf("anonymous row: x=%v y=%v", rx, ry)
	}
	if rz := rectOf(t, p, "z"); !near(rz.Y, ry.Y+ry.H) {
		t.Errorf("row group in its own anonymous table: z=%v", rz)
	}
}

func TestTableSpans(t *testing.T) {
	p := newTestPage(t, tblCSS+`<table style="border-spacing:0">
<tr><td id=a rowspan=2><div class=c style="height:50px"></div></td><td id=b><div class=c></div></td></tr>
<tr><td id=c><div class=c></div></td></tr>
<tr><td id=d colspan=0><div class=c></div></td></tr></table>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 30, 50)
	// The spanning cell needs 50; the rows share the 10px it lacks.
	wantRect(t, p, "b", 30, 0, 30, 25)
	wantRect(t, p, "c", 30, 25, 30, 25)
	// colspan=0 is read as 1.
	wantRect(t, p, "d", 0, 50, 30, 20)
}

func TestTableCollapsedBorders(t *testing.T) {
	p := newTestPage(t, tblCSS+`<table id=t style="border-collapse:collapse;border:4px solid">
<tr><td id=a style="border:2px solid"><div class=c></div></td><td id=b style="border:6px solid"><div class=c></div></td></tr></table>`, 800, 600)
	// The table's outer border is half the widest edge on each side; each cell
	// takes half of the winning border on its sides.
	wantRect(t, p, "t", 0, 0, 2+35+36+3, 3+26+3)
	wantRect(t, p, "a", 2, 3, 35, 26)
	wantRect(t, p, "b", 37, 3, 36, 26)
}

func TestTableFixedLayout(t *testing.T) {
	p := newTestPage(t, tblCSS+`<table id=t style="table-layout:fixed;width:300px;border-spacing:0">
<tr><td id=a style="width:100px"><div class=c style="width:500px"></div></td><td id=b><div class=c></div></td><td id=c></td></tr></table>`, 800, 600)
	// Content never widens a fixed column; the unspecified ones share the rest.
	wantRect(t, p, "a", 0, 0, 100, 20)
	wantRect(t, p, "b", 100, 0, 100, 20)
	wantRect(t, p, "c", 200, 0, 100, 20)
}

func TestTablePercentColumns(t *testing.T) {
	p := newTestPage(t, tblCSS+`<table style="width:400px;border-spacing:0">
<tr><td id=a style="width:70%"><div class=c></div></td><td id=b style="width:60%"><div class=c></div></td></tr></table>`, 800, 600)
	// Percentages beyond 100 are cut off, so the second column gets 30%.
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if !near(a.W, 280) || !near(b.W, 120) {
		t.Errorf("widths %v %v, want 280 120", a.W, b.W)
	}
}

func TestTableCaptionsAndAlignment(t *testing.T) {
	p := newTestPage(t, tblCSS+`<table id=t style="border-spacing:0;height:100px">
<caption id=top style="height:10px"></caption><caption id=bot style="caption-side:bottom;height:12px"></caption>
<tr><td id=a style="vertical-align:bottom"><div class=c></div></td></tr></table>`, 800, 600)
	// The table's height is the grid's; captions come on top of it.
	wantRect(t, p, "t", 0, 0, 30, 122)
	wantRect(t, p, "top", 0, 0, 30, 10)
	wantRect(t, p, "a", 0, 10, 30, 100)
	wantRect(t, p, "bot", 0, 110, 30, 12)
}

func TestTableVisibilityCollapse(t *testing.T) {
	p := newTestPage(t, tblCSS+`<table style="border-spacing:2px">
<colgroup><col><col style="visibility:collapse"><col></colgroup>
<tr><td id=a><div class=c></div></td><td id=b><div class=c style="width:99px"></div></td><td id=c><div class=c></div></td></tr></table>`, 800, 600)
	// The column's cells still size it in the table, but it takes no room.
	wantRect(t, p, "c", 34, 2, 30, 20)
}

func TestTableHints(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}</style><table id=t border=1 cellspacing=3 cellpadding=5><tr><td id=a></td></tr></table>`, 800, 600)
	// Table border 1, spacing 3; the cell has 1px of border and 5 of padding.
	wantRect(t, p, "a", 4, 4, 12, 12)
	wantRect(t, p, "t", 0, 0, 20, 20)
}

func TestTableDistributeAutoWidth(t *testing.T) {
	cons := []colCons{{min: 10, max: 40, pct: -1, fixed: -1}, {min: 10, max: 20, pct: -1, fixed: -1}}
	sum := func(w []float64) (s float64) {
		for _, x := range w {
			s += x
		}
		return
	}
	for _, avail := range []float64{5, 20, 35, 60, 100, 600} {
		w := distributeAutoWidth(cons, avail)
		want := avail
		if avail < 20 {
			want = 20 // never below the minimum widths
		}
		if !near(sum(w), want) {
			t.Errorf("avail %v: widths %v sum %v, want %v", avail, w, sum(w), want)
		}
	}
	w := distributeAutoWidth(cons, 60)
	if !near(w[0], 40) || !near(w[1], 20) {
		t.Errorf("max-content fit: %v", w)
	}
	w = distributeAutoWidth(cons, 90)
	if !near(w[0], 40+30*40.0/60) || !near(w[1], 20+30*20.0/60) {
		t.Errorf("excess in proportion to max-content: %v", w)
	}
}

// A hostile grid costs bounded work: spans are clamped and cells beyond the
// slot budget are dropped.
func TestTableHostileSpans(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<table>`)
	for i := 0; i < 2000; i++ {
		sb.WriteString(`<tr><td colspan=999999999 rowspan=999999999>x<td colspan=1000 rowspan=65534>y</tr>`)
	}
	sb.WriteString(`</table>`)
	start := time.Now()
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, sb.String())); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if time.Since(start) > 60*time.Second {
		t.Errorf("hostile spans took %v", time.Since(start))
	}
}

func TestTableDeepNesting(t *testing.T) {
	src := strings.Repeat(`<table><tr><td>`, 900) + `x` + strings.Repeat(`</td></tr></table>`, 900)
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t), Limits: Limits{MaxBoxDepth: 64}})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
}

// Changing a cell relays out the table to the same geometry as a fresh load.
func TestTableRelayoutEqualsFresh(t *testing.T) {
	const a = tblCSS + `<table style="border-collapse:collapse"><tr><td id=a style="border:2px solid"><div class=c></div></td><td><div class=c></div></td></tr></table>`
	const b = tblCSS + `<table style="border-collapse:collapse"><tr><td id=a style="border:6px solid"><div class=c></div></td><td><div class=c></div></td></tr></table>`
	p := newTestPage(t, a, 800, 600)
	id := byID(t, p, "a")
	st := *p.Tree().Style(id)
	for i := range st.BorderWidth {
		st.BorderWidth[i] = 6
	}
	p.Tree().SetStyle(id, &st)
	p.Layout()
	fresh := newTestPage(t, b, 800, 600)
	if got, want := dumpGeometry(p), dumpGeometry(fresh); got != want {
		t.Errorf("relayout differs from a fresh layout:\n%s\nwant\n%s", got, want)
	}
}

func FuzzTableLayout(f *testing.F) {
	for _, s := range []string{
		`<table><tr><td colspan=2 rowspan=2>a<td>b<tr><td>c</table>`,
		`<table style="table-layout:fixed;width:50px"><col width=30><col span=3><tr><td width=10%>a<td>b</table>`,
		`<table style="border-collapse:collapse"><thead style="visibility:collapse"><tr><td style="border:3px double red">x</table>`,
		`<div style="display:table-cell">a</div><span style="display:table-row">b</span><caption>c</caption>`,
		`<table><caption style="caption-side:bottom">c<tr><th rowspan=0>h<td style="height:5000px">x</table>`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 4000 {
			return
		}
		p := fuzzPage(t, src, 600, 400)
		if p == nil {
			return
		}
		p.Layout()
		first := dumpGeometry(p)
		q := fuzzPage(t, src, 600, 400)
		q.Layout()
		if first != dumpGeometry(q) {
			t.Errorf("layout is not deterministic")
		}
	})
}

func tenKRowsHTML() string {
	var sb strings.Builder
	sb.WriteString(`<style>td{padding:2px 6px}</style><table style="border-collapse:collapse"><thead><tr><th>id<th>name<th>qty<th>price</tr></thead><tbody>`)
	for i := 0; i < 10000; i++ {
		fmt.Fprintf(&sb, `<tr><td>%d<td>item number %d<td>%d<td>%d.50</tr>`, i, i, i%97, i%13)
	}
	sb.WriteString(`</tbody></table>`)
	return sb.String()
}

// BenchmarkTable10kRows loads a 10,000-row table (40,000 cells) and lays it
// out; most of the time is the style cascade.
func BenchmarkTable10kRows(b *testing.B) {
	fonts := loadTestFonts(b)
	doc := parseHTML(b, tenKRowsHTML())
	b.ReportAllocs()
	for b.Loop() {
		p := NewPage(Options{Width: 1280, Height: 800, Fonts: fonts})
		if err := p.LoadDocument(doc); err != nil {
			b.Fatal(err)
		}
		p.Layout()
		if p.Root() == nil || p.Root().H < 10000 {
			b.Fatal("table was not laid out")
		}
	}
}

// BenchmarkTable10kRowsRelayout lays the loaded table out again at another
// width: column sizing, row heights and every cell.
func BenchmarkTable10kRowsRelayout(b *testing.B) {
	p := newTestPage(b, tenKRowsHTML(), 1280, 800)
	if p.Root().H < 10000 {
		b.Fatal("table was not laid out")
	}
	w := 1280.0
	b.ReportAllocs()
	for b.Loop() {
		if w == 1280 {
			w = 1000
		} else {
			w = 1280
		}
		p.SetViewport(w, 800)
		p.Layout()
	}
}

// An absolutely positioned child of a table box takes no part in the grid but
// still gets its box, placed against its containing block (CSS 2.2 section
// 10.6.4), also when the table has nothing else in it.
func TestAbsoluteChildOfEmptyTable(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:table"><div id=a style="position:absolute;bottom:0;left:0"><div style="width:10px;height:10px"></div></div></div></body>`, 800, 600)
	wantRect(t, p, "a", 0, 590, 10, 10)
}

// Rows with cells of a stated height are fixed: the height of a table goes to
// the auto row, and an empty cell's baseline is its box bottom, so an
// inline-table sits on the line by its first row's bottom.
func TestTableHeightGoesToAutoRowAndEmptyCellBaseline(t *testing.T) {
	p := newTestPage(t, `<body style="margin:8px"><div id=t style="display:inline-table;height:224px;width:320px"><div id=r1 style="display:table-row"><div style="display:table-cell;height:64px;width:64px"></div></div><div id=r2 style="display:table-row"><div style="display:table-cell"></div></div><div id=r3 style="display:table-row"><div style="display:table-cell;height:64px"></div></div></div>`, 800, 600)
	wantRect(t, p, "r1", 8, 8, 320, 64)
	wantRect(t, p, "r2", 8, 72, 320, 96)
	wantRect(t, p, "r3", 8, 168, 320, 64)
}

// A transformed row contains the fixed and absolute boxes of its cells: they
// are placed against the row's box, not the viewport (CSS Transforms 1
// section 2).
func TestTableTransformedRowContainsFixedAndAbsolute(t *testing.T) {
	p := newTestPage(t, tblCSS+`<div style="height:50px"></div><table style="border-spacing:0"><tr id=r style="transform:translateX(7px)"><td id=a><div class=c></div><div id=f style="position:fixed;left:10px;top:15px;width:5px;height:5px"></div><div id=s style="position:absolute;right:0;bottom:0;width:5px;height:5px"></div></td></tr></table>`, 800, 600)
	wantRect(t, p, "r", 7, 50, 30, 20)
	wantRect(t, p, "f", 17, 65, 5, 5)
	wantRect(t, p, "s", 32, 65, 5, 5)
	// Edited in place, the page still equals a fresh one.
	id := byID(t, p, "r")
	st := *p.Tree().Style(id)
	st.Transform, st.ContainsFixed = "", false
	p.Tree().SetStyle(id, &st)
	p.Layout()
	wantRect(t, p, "f", 10, 15, 5, 5)
	fresh := newTestPage(t, tblCSS+`<div style="height:50px"></div><table style="border-spacing:0"><tr id=r><td id=a><div class=c></div><div id=f style="position:fixed;left:10px;top:15px;width:5px;height:5px"></div><div id=s style="position:absolute;right:0;bottom:0;width:5px;height:5px"></div></td></tr></table>`, 800, 600)
	if got, want := dumpGeometry(p), dumpGeometry(fresh); got != want {
		t.Errorf("relayout differs from a fresh layout:\n%s\nwant\n%s", got, want)
	}
}
