package onerender

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// paintedTexts returns, for each word starting with "w", the pages whose page
// area it is painted in.
func paintedTexts(t *testing.T, pd *PagedDocument) map[string][]int {
	t.Helper()
	out := map[string][]int{}
	l := NewDisplayList()
	for i, pb := range pd.Pages {
		if err := pd.PaintPage(l, i, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for j := 0; j < l.Len(); j++ {
			if l.Item(j).Kind != ItemGlyphRun {
				continue
			}
			r := l.RunOf(j)
			if r.Origin[1] < pb.Area.Y-2 || r.Origin[1] > pb.Area.Y+pb.Area.H+6 {
				continue
			}
			for _, w := range strings.Fields(r.Text) {
				if p := out[w]; strings.HasPrefix(w, "w") && (len(p) == 0 || p[len(p)-1] != i) {
					out[w] = append(p, i)
				}
			}
		}
	}
	return out
}

func repeatBlock(h int, text string) string {
	return fmt.Sprintf(`<div style="height:%dpx">%s</div>`, h, text)
}

func repeatTable(style string, head, foot, body int) string {
	s := `<table style="` + style + `">`
	if head > 0 {
		s += `<thead><tr><td>` + repeatBlock(head, "whead") + `</td></tr></thead>`
	}
	if foot > 0 {
		s += `<tfoot><tr><td>` + repeatBlock(foot, "wfoot") + `</td></tr></tfoot>`
	}
	return s + `<tbody><tr><td>` + repeatBlock(body, "wbody") + `</td></tr></tbody></table>`
}

// checkRepeatPages paginates body between two marked lines on 300px by 300px
// pages with no margin and checks that both lines and every word of want are
// painted on a page, on at most max pages.
func checkRepeatPages(t *testing.T, body string, max int, want ...string) map[string][]int {
	t.Helper()
	_, pd := paginateHTML(t, `<style>body{margin:0}p{margin:0}</style><p>wbefore</p>`+body+`<p>wafter</p>`, 300, 300, [4]float64{})
	if len(pd.Pages) > max {
		t.Fatalf("%d pages, want at most %d", len(pd.Pages), max)
	}
	got := paintedTexts(t, pd)
	for _, w := range append(want, "wbefore", "wafter") {
		if len(got[w]) == 0 {
			t.Errorf("%s is painted on none of the %d pages", w, len(pd.Pages))
		}
	}
	return got
}

// A header or footer group repeats on the pages of its table only while it is
// at most a quarter of the page, each of the two by itself (observed in
// browsers).
func TestPagedTallTableGroupsDoNotRepeat(t *testing.T) {
	for _, c := range []struct {
		name             string
		head, foot       int
		headRep, footRep bool
	}{
		{"small", 60, 60, true, true},
		// The cell's padding makes each group 2px taller than its block.
		{"at the limit", 73, 73, true, true},
		{"over the limit", 74, 74, false, false},
		{"tall header", 90, 40, false, true},
		{"tall footer", 40, 90, true, false},
		{"both tall", 200, 200, false, false},
		{"taller than the page", 500, 500, false, false},
	} {
		got := checkRepeatPages(t, repeatTable("", c.head, c.foot, 1200), 16, "whead", "wfoot", "wbody")
		if rep := len(got["whead"]) > 1; rep != c.headRep && c.head <= 290 {
			t.Errorf("%s: header painted on pages %v", c.name, got["whead"])
		}
		if rep := len(got["wfoot"]) > 1; rep != c.footRep && c.foot <= 290 {
			t.Errorf("%s: footer painted on pages %v", c.name, got["wfoot"])
		}
	}
}

// A table that a negative margin pulls above the first page continues nothing
// there, so no header is drawn over that page and the content before it.
func TestPagedNoRepeatOnFirstPage(t *testing.T) {
	_, pd := paginateHTML(t, `<style>body{margin:0}p{margin:0}</style>`+repeatBlock(100, "wbefore")+repeatTable("margin-top:-150px", 40, 0, 600), 300, 300, [4]float64{})
	got := paintedTexts(t, pd)
	if len(got["wbefore"]) == 0 {
		t.Error("the text before the table is gone")
	}
	for _, p := range got["whead"] {
		if p == 0 {
			t.Errorf("a header pulled off the first page is drawn on it: %v", got["whead"])
		}
	}
}

// A header is drawn again on the page that starts inside the table's bottom
// edge or footer, and takes its room there.
func TestPagedRepeatedHeaderTakesRoomNearTableEnd(t *testing.T) {
	for h := 150; h < 320; h++ {
		checkRepeatPages(t, repeatTable("border-bottom:40px solid", 40, 90, h), 6, "wbody", "wfoot")
		if t.Failed() {
			t.Fatalf("body of %dpx", h)
		}
	}
}

// Nested tables reserve room for every header drawn again.
func TestPagedNestedRepeatedGroups(t *testing.T) {
	for _, depth := range []int{2, 3, 8, 40} {
		inner := ""
		want := []string{}
		for i := 0; i < 40; i++ {
			w := fmt.Sprintf("wrow%d", i)
			inner += `<tr><td>` + w + `</td></tr>`
			want = append(want, w)
		}
		inner = `<table><thead><tr><td>` + repeatBlock(60, "whead") + `</td></tr></thead><tbody>` + inner + `</tbody></table>`
		for i := 1; i < depth; i++ {
			inner = `<table><thead><tr><td>` + repeatBlock(60, "whead") + `</td></tr></thead><tbody><tr><td>` + inner + `</td></tr></tbody></table>`
		}
		checkRepeatPages(t, inner, 40+depth*2, want...)
		if t.Failed() {
			t.Fatalf("depth %d", depth)
		}
	}
}

// The edges a cloned box draws again leave room for content, too.
func TestPagedTallClonedEdges(t *testing.T) {
	for _, css := range []string{"padding-top:400px", "padding:200px 0", "border-bottom:290px solid", "padding:80px 0"} {
		body := `<div style="box-decoration-break:clone;` + css + `">` + repeatBlock(400, "wa") + repeatBlock(400, "wb") + `</div>`
		checkRepeatPages(t, body, 24, "wa", "wb")
		if t.Failed() {
			t.Fatal(css)
		}
	}
}

type repeatGen struct {
	r     *rand.Rand
	words []string
	// tall is the height of everything generated laid end to end, and units
	// the number of boxes.
	tall, units int
	// bare says the table being generated has no box around it.
	bare bool
	// columns says it lies in columns, which are given no box that asks not
	// to be broken: one taller than a page is not laid out well there.
	columns bool
}

func (g *repeatGen) block(h int) string {
	w := fmt.Sprintf("w%d", len(g.words))
	g.words = append(g.words, w)
	// Never less than the line the text takes, so that it does not hang out
	// of its box and off the page.
	h = max(h, 20)
	g.tall += h
	g.units++
	style := fmt.Sprintf("height:%dpx", h)
	if g.r.IntN(6) == 0 && !g.columns {
		style += ";break-inside:avoid"
	}
	return `<div style="` + style + `">` + w + `</div>`
}

func (g *repeatGen) pick(s ...string) string {
	v := s[g.r.IntN(len(s))]
	if g.columns && v == "break-inside:avoid" {
		return ""
	}
	return v
}

func (g *repeatGen) table(pageH, depth int) string {
	css := g.r.IntN(5) == 0
	tag := func(name, display, style, body string) string {
		if css {
			return `<div style="display:` + display + `;` + style + `">` + body + `</div>`
		}
		return `<` + name + ` style="` + style + `">` + body + `</` + name + `>`
	}
	cell := func(body string) string {
		return tag("td", "table-cell", g.pick("", "", "padding:30px 0", "border:8px solid"), body)
	}
	row := func(body string) string {
		g.units++
		g.tall += 80
		return tag("tr", "table-row", g.pick("", "", "break-inside:avoid"), cell(body))
	}
	size := func() int {
		switch g.r.IntN(4) {
		case 0:
			return g.r.IntN(pageH*3/2 + 1)
		case 1:
			return g.r.IntN(pageH/2 + 1)
		}
		return g.r.IntN(pageH/5 + 1)
	}
	s := ""
	if g.r.IntN(5) == 0 {
		s += tag("caption", "table-caption", "", g.block(size()/3))
	}
	for _, p := range [][2]string{{"thead", "table-header-group"}, {"tfoot", "table-footer-group"}} {
		if g.r.IntN(3) > 0 {
			s += tag(p[0], p[1], g.pick("", "", "", "break-inside:avoid", "border:20px solid"), row(g.block(size())))
		}
	}
	body := ""
	for range 1 + g.r.IntN(5) {
		b := g.block(size())
		if depth < 2 && g.r.IntN(4) == 0 {
			b += g.table(pageH, depth+1)
		}
		body += row(b)
	}
	if !css && g.r.IntN(5) == 0 {
		body = `<tr><td rowspan="2">` + g.block(size()) + `</td><td>` + g.block(size()) + `</td></tr><tr><td>` + g.block(size()) + `</td></tr>` + body
	}
	s += tag("tbody", "table-row-group", "", body)
	style := g.pick("", "", "border-collapse:collapse", "border:30px solid", "padding:20px")
	if depth == 0 && g.bare && g.r.IntN(3) == 0 {
		// Never more than the filler above, so nothing is pulled off the
		// first page.
		style += fmt.Sprintf(";margin-top:%dpx", g.r.IntN(700)-500)
	}
	return tag("table", "table", style, s)
}

// Random tables with groups of any height, margins and nesting on any page
// size paint every text and take a number of pages bounded by their content.
func TestPagedRepeatedGroupsProperty(t *testing.T) {
	n := 400
	if testing.Short() {
		n = 60
	}
	for seed := range n {
		g := &repeatGen{r: rand.New(rand.NewPCG(uint64(seed), 7))}
		pageW, pageH := 200+g.r.IntN(400), 160+g.r.IntN(600)
		body := `<div style="height:500px">wfirst</div>`
		for range 1 + g.r.IntN(2) {
			// A box around the table is picked first: a negative margin is only
			// given to a table that has none, so that nothing is pulled above a
			// box that may start a page of its own.
			wrap := g.r.IntN(8)
			g.bare, g.columns = wrap > 1, wrap == 0
			tbl := g.table(pageH, 0)
			switch wrap {
			case 0:
				tbl = `<div style="column-count:2">` + tbl + `</div>`
			case 1:
				tbl = `<div style="box-decoration-break:clone;border-top:` + fmt.Sprint(g.r.IntN(pageH)) + `px solid">` + tbl + `</div>`
			}
			body += tbl + g.block(20)
		}
		src := `<style>body{margin:0}</style>` + body + `<p>wlast</p>`
		_, pd := paginateHTML(t, src, float64(pageW), float64(pageH), [4]float64{20, 20, 20, 20})
		h := pageH - 40
		if bound := 4 + 6*(g.tall+600)/h + g.units; len(pd.Pages) > bound || pd.Truncated {
			t.Errorf("seed %d: %d pages, bound %d, truncated %v", seed, len(pd.Pages), bound, pd.Truncated)
		}
		got := paintedTexts(t, pd)
		for _, w := range append(g.words, "wfirst", "wlast") {
			if len(got[w]) == 0 {
				t.Errorf("seed %d: %s is painted on none of the %d pages (%dx%d)", seed, w, len(pd.Pages), pageW, pageH)
				break
			}
		}
		if t.Failed() {
			t.Log(src)
			t.FailNow()
		}
	}
}

// Columns after a table with a repeated header take the room the header
// leaves, so none of their lines ends up under the page.
func TestPagedColumnsBelowRepeatedHeader(t *testing.T) {
	for _, head := range []int{40, 60} {
		lines, want := "", []string{}
		for i := range 60 {
			w := fmt.Sprintf("wline%d", i)
			lines += repeatBlock(20, w)
			want = append(want, w)
		}
		checkRepeatPages(t, repeatTable("", head, 0, 400)+`<div style="column-count:2">`+lines+`</div>`, 6, want...)
	}
}

// Tables side by side grow by their own repeated headers, not by each
// other's, and a repeated header keeps the spacing below it.
func TestPagedRepeatedHeadersSideBySideAndSpaced(t *testing.T) {
	for name, wrap := range map[string]func(a, b string) string{
		"cells":   func(a, b string) string { return `<table><tr><td>` + a + `</td><td>` + b + `</td></tr></table>` },
		"flex":    func(a, b string) string { return `<div style="display:flex">` + a + b + `</div>` },
		"spacing": func(a, _ string) string { return `<style>table{border-spacing:0 40px}</style>` + a },
	} {
		for n := 5; n < 30; n += 2 {
			for _, rh := range []int{20, 23, 31, 47} {
				tables := [2]string{}
				var want []string
				for k := range tables {
					s := `<table><thead><tr><td>` + repeatBlock(50, "whead") + `</td></tr></thead>`
					for i := range n {
						w := fmt.Sprintf("w%d-%d", k, i)
						s += `<tr><td>` + repeatBlock(rh, w) + `</td></tr>`
						if k == 0 || name != "spacing" {
							want = append(want, w)
						}
					}
					tables[k] = s + `</table>`
				}
				checkRepeatPages(t, wrap(tables[0], tables[1]), 40, want...)
				if t.Failed() {
					t.Fatalf("%s: %d rows of %dpx", name, n, rh)
				}
			}
		}
	}
}

// Whatever makes a header or footer group tall, in whichever table and however
// deeply nested, every row and the text around the table is painted, on a
// number of pages bounded by the content.
func TestPagedRepeatedGroupVariants(t *testing.T) {
	rows, want := "", []string{}
	for i := range 30 {
		w := fmt.Sprintf("wr%d", i)
		rows += `<tr><td>` + repeatBlock(30, w) + `</td></tr>`
		want = append(want, w)
	}
	tbl := func(style, head, foot, body string) string {
		return `<table style="` + style + `"><thead>` + head + `</thead><tfoot>` + foot + `</tfoot><tbody>` + body + `</tbody></table>`
	}
	// Each makes a group tall in its own way; W stands for its text.
	tall := map[string]string{
		"padding":     `<tr><td style="padding:200px 0">W</td></tr>`,
		"border":      `<tr><td style="border-top:400px solid">W</td></tr>`,
		"line height": `<tr><td style="line-height:400px">W</td></tr>`,
		"rowspan":     `<tr><td rowspan="2">W</td><td style="height:200px">x</td></tr><tr><td style="height:200px">y</td></tr>`,
		"image":       `<tr><td>W<img width="10" height="400" style="display:block"></td></tr>`,
		"min height":  `<tr><td><div style="min-height:400px">W</div></td></tr>`,
		"row height":  `<tr style="height:400px"><td>W</td></tr>`,
	}
	small := `<tr><td>` + repeatBlock(20, "whead") + `</td></tr>`
	foot := `<tr><td>wfoot</td></tr>`
	cases := map[string]string{}
	for name, h := range tall {
		head, tail := strings.ReplaceAll(h, "W", "whead"), strings.ReplaceAll(h, "W", "wfoot")
		cases["tall header, "+name] = tbl("", head, foot, rows)
		cases["tall footer, "+name] = tbl("", small, tail, rows)
		cases["tall inner header, "+name] = tbl("", small, foot, `<tr><td>`+tbl("", head, "", rows)+`</td></tr>`)
	}
	cases["group border"] = `<table style="border-collapse:collapse"><thead style="border:300px solid">` + small + `</thead><tbody>` + rows + `</tbody></table>`
	cases["wide spacing"] = tbl("border-spacing:0 250px", small, foot, rows)
	cases["spacing"] = tbl("border-spacing:0 60px", small, foot, rows)
	cases["table border and padding"] = tbl("border:100px solid;padding:100px", small, foot, rows)
	cases["table height"] = tbl("height:2000px", small, foot, rows)
	nested := rows
	for range 12 {
		nested = `<tr><td>` + tbl("", small, foot, nested) + `</td></tr>`
	}
	cases["nested"] = tbl("", small, foot, nested)
	div := func(d, b string) string { return `<div style="display:` + d + `">` + b + `</div>` }
	drow := func(b string) string { return div("table-row", div("table-cell", b)) }
	cells := ""
	for _, w := range want {
		cells += drow(repeatBlock(30, w))
	}
	cases["display groups"] = div("table", `<div style="display:table-header-group;break-inside:avoid">`+drow(repeatBlock(200, "whead"))+`</div><div style="display:table-footer-group;break-inside:avoid">`+drow(repeatBlock(200, "wfoot"))+`</div>`+cells)
	padded := strings.ReplaceAll(tall["min height"], "W", "whead")
	cases["tall header in columns"] = `<div style="column-count:2">` + tbl("", padded, foot, rows) + `</div>`
	cases["small groups in columns"] = `<div style="column-count:2">` + tbl("", small, foot, rows) + `</div>`
	cases["empty rows"] = tbl("", padded, strings.ReplaceAll(padded, "whead", "wfoot"), strings.Repeat("<tr></tr><tr><td></td></tr>", 100)+rows)
	cases["no body"] = tbl("", padded, strings.ReplaceAll(padded, "whead", "wfoot"), "")
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rest := want
			if name == "no body" {
				rest = []string{"whead", "wfoot"}
			}
			checkRepeatPages(t, body, 40, rest...)
		})
	}
}

// A page that its margins leave no room on still gets through the content.
func TestPagedRepeatedGroupsOnPageWithoutRoom(t *testing.T) {
	_, pd := paginateHTML(t, repeatTable("", 40, 40, 100)+`<p>wafter</p>`, 100, 100, [4]float64{80, 80, 80, 80})
	if pd.Truncated || len(pd.Pages) > 600 {
		t.Fatalf("%d pages, truncated %v", len(pd.Pages), pd.Truncated)
	}
}

// What a spanning cell holds below its first row is painted when the page
// ends with that row (CSS Tables 3 section 6).
func TestPagedSpanningCellPastPageEnd(t *testing.T) {
	for _, css := range []string{"border-collapse:collapse", "border-spacing:0", "border-spacing:0 2px"} {
		_, pd := paginateHTML(t, `<style>body{margin:0}td{padding:0}</style><table style="`+css+`"><tr style="break-after:page"><td rowspan="2"><div style="height:37px;break-inside:avoid">wspan</div></td><td><div style="height:23px">a</div></td></tr><tr><td><div style="height:100px">b</div></td></tr></table>`, 300, 300, [4]float64{})
		if len(paintedTexts(t, pd)["wspan"]) == 0 {
			t.Errorf("%s: the spanning cell's text is painted on no page", css)
		}
	}
}

// A group of a table inside another is measured against what the page has
// left under the groups repeated around it (observed in browsers).
func TestPagedNestedGroupShare(t *testing.T) {
	for _, c := range []struct{ outer, inner, want int }{{40, 60, 2}, {90, 60, 2}, {90, 90, 1}, {60, 85, 2}, {60, 90, 1}} {
		rows := ""
		for range 30 {
			rows += `<tr><td>` + repeatBlock(40, "r") + `</td></tr>`
		}
		head := func(h int, w string) string {
			return `<table style="border-collapse:collapse"><thead><tr><td style="padding:0">` + repeatBlock(h, w) + `</td></tr></thead><tbody>`
		}
		_, pd := paginateHTML(t, `<style>body{margin:0}td{padding:0}</style>`+head(c.outer, "wouter")+`<tr><td>`+head(c.inner, "winner")+rows+`</tbody></table></td></tr></tbody></table>`, 300, 400, [4]float64{})
		got := paintedTexts(t, pd)
		if len(got["wouter"]) < 2 || min(len(got["winner"]), 2) != c.want {
			t.Errorf("groups of %d and %d: painted on pages %v and %v", c.outer, c.inner, got["wouter"], got["winner"])
		}
	}
}

// fragmentsPast returns the pages on which a box ends below the page area or
// a table cell is taller than tallest.
func fragmentsPast(pd *PagedDocument, h, tallest float64) []int {
	var out []int
	for i, pb := range pd.Pages {
		var walk func(f *Fragment, y float64) bool
		walk = func(f *Fragment, y float64) bool {
			if y+f.H > h+0.5 || f.Box != nil && f.Box.Style.Display == DisplayTableCell && f.H > tallest+0.5 {
				return true
			}
			for _, c := range f.Children {
				if walk(c, y+c.Y) {
					return true
				}
			}
			return false
		}
		if pb.Content != nil && walk(pb.Content, pb.Content.Y) {
			out = append(out, i)
		}
	}
	return out
}

// What stands beside or after a repeated group on a page has that much less of
// the page: cells and columns end where the page does.
func TestPagedRepeatedGroupsLeaveRoomBeside(t *testing.T) {
	rows := func(n int) (s string) {
		for range n {
			s += `<tr><td>` + repeatBlock(40, "r") + `</td></tr>`
		}
		return s
	}
	table := func(head, foot int, body string) string {
		s := `<table style="border-collapse:collapse">`
		if head > 0 {
			s += `<thead><tr><td>` + repeatBlock(head, "h") + `</td></tr></thead>`
		}
		if foot > 0 {
			s += `<tfoot><tr><td>` + repeatBlock(foot, "f") + `</td></tr></tfoot>`
		}
		return s + `<tbody>` + body + `</tbody></table>`
	}
	lines := strings.Repeat(repeatBlock(20, "l"), 40)
	// Cells around a nested table are as tall as what a page has left; the
	// others are no taller than the tallest row.
	for name, body := range map[string]string{
		"footer":  table(0, 90, rows(20)),
		"header":  table(90, 0, rows(20)),
		"nested":  table(60, 30, `<tr><td>`+table(40, 20, rows(20))+`</td></tr>`),
		"columns": table(60, 0, rows(12)) + `<div style="column-count:2">` + lines + `</div>`,
	} {
		_, pd := paginateHTML(t, `<style>body{margin:0}td{padding:0}</style>`+body, 300, 400, [4]float64{})
		tallest := 90.0
		if name == "nested" {
			tallest = 400
		}
		if got := fragmentsPast(pd, 400, tallest); got != nil {
			t.Errorf("%s: boxes too long on pages %v of %d", name, got, len(pd.Pages))
		}
	}
}

// A footer too tall to repeat does not take the last row with it to the next
// page.
func TestPagedTallFooterLeavesLastRow(t *testing.T) {
	rows := ""
	for i := range 10 {
		rows += `<tr><td>` + repeatBlock(30, fmt.Sprintf("wr%d", i)) + `</td></tr>`
	}
	_, pd := paginateHTML(t, `<style>body{margin:0}td{padding:0}</style><table style="border-collapse:collapse"><tfoot><tr><td>`+repeatBlock(100, "wfoot")+`</td></tr></tfoot><tbody>`+rows+`</tbody></table>`, 300, 300, [4]float64{})
	got := paintedTexts(t, pd)
	if fmt.Sprint(got["wr9"], got["wfoot"]) != "[0] [1]" {
		t.Errorf("last row on pages %v, footer on %v; want [0] and [1]", got["wr9"], got["wfoot"])
	}
}

// The spacing under a repeated footer stays between it and the page's end.
func TestPagedRepeatedFooterKeepsSpacing(t *testing.T) {
	rows := strings.Repeat(`<tr><td>`+repeatBlock(40, "r")+`</td></tr>`, 12)
	_, pd := paginateHTML(t, `<style>body{margin:0}td{padding:0}</style><table style="border-spacing:0 30px"><tfoot><tr><td>`+repeatBlock(20, "wfoot")+`</td></tr></tfoot><tbody>`+rows+`</tbody></table>`, 300, 300, [4]float64{})
	l := NewDisplayList()
	if err := pd.PaintPage(l, 0, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for j := range l.Len() {
		if l.Item(j).Kind == ItemGlyphRun && l.RunOf(j).Text == "wfoot" {
			if y := l.RunOf(j).Origin[1]; y > 270 {
				t.Errorf("footer's baseline at %v, want it in the footer's box from 250 to 270", y)
			}
			return
		}
	}
	t.Error("no footer on the first page")
}

// A thead or tfoot whose break-inside is declared auto does not repeat, as in
// browsers, whose style sheet gives the two break-inside: avoid; revert goes
// back to that.
func TestPagedBreakableGroupDoesNotRepeat(t *testing.T) {
	for _, c := range []struct {
		css     string
		repeats bool
	}{
		{"", true},
		{"thead{break-inside:avoid}", true},
		{"thead{break-inside:auto}", false},
		{"thead{page-break-inside:auto}", false},
		{"thead{break-inside:initial}", false},
		{"thead{break-inside:revert}", true},
	} {
		got := checkRepeatPages(t, "<style>"+c.css+"</style>"+repeatTable("", 40, 0, 900), 8, "whead", "wbody")
		if rep := len(got["whead"]) > 1; rep != c.repeats {
			t.Errorf("%q: header on pages %v, repeats %v", c.css, got["whead"], c.repeats)
		}
	}
}
