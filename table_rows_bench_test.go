package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// tableRowsPage is a table of n rows with automatic or fixed layout and
// separate borders, the shape whose rows can be laid out one at a time.
func tableRowsPage(n int, fixed, cellH bool) string {
	var sb strings.Builder
	lay := ""
	if fixed {
		lay = ";table-layout:fixed;width:600px"
	}
	td := "padding:2px 6px"
	if cellH {
		td += ";height:20px"
	}
	fmt.Fprintf(&sb, `<!doctype html><body style="margin:0"><style>td{%s}</style><table id=t style="border-spacing:0%s"><tbody id=b>`, td, lay)
	for i := range n {
		fmt.Fprintf(&sb, `<tr><td>%d<td>item number %d<td>%d<td>%d.50</tr>`, i, i, i%97, i%13)
	}
	sb.WriteString(`</tbody></table>`)
	return sb.String()
}

// BenchmarkTableRowInsertDelete adds a row to the middle of a long table and
// takes it out again, running the whole frame (update, layout, paint).
func BenchmarkTableRowInsertDelete(b *testing.B) {
	for _, fixed := range []bool{false, true} {
		b.Run(fmt.Sprintf("fixed=%v/rows=10000", fixed), func(b *testing.B) { tableRowsBench(b, 10000, fixed, false, "insert") })
	}
	b.Run("cellheight/rows=10000", func(b *testing.B) { tableRowsBench(b, 10000, false, true, "insert") })
}

// BenchmarkTableRowCellEdit changes the text of a cell in a long table and
// runs the whole frame.
func BenchmarkTableRowCellEdit(b *testing.B) {
	for _, fixed := range []bool{false, true} {
		b.Run(fmt.Sprintf("fixed=%v/rows=10000", fixed), func(b *testing.B) { tableRowsBench(b, 10000, fixed, false, "edit") })
	}
}

func tableRowsBench(b *testing.B, n int, fixed, cellH bool, mode string) {
	doc := parseHTML(b, tableRowsPage(n, fixed, cellH))
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(b)})
	if err := p.LoadDocument(doc); err != nil {
		b.Fatal(err)
	}
	p.Layout()
	l := NewDisplayList()
	paintFrame(b, p, l)
	add := true
	flip := false
	step := func() {
		body := doc.ElementByID("b")
		mid := body.FirstChild()
		for range n / 2 {
			mid = mid.NextSibling()
		}
		ed := doc.Edit()
		switch {
		case mode == "edit":
			flip = !flip
			s := "item number"
			if flip {
				s = "item no"
			}
			_ = ed.ReplaceText(mid.FirstChild().NextSibling().FirstChild(), s)
		case add:
			_ = ed.InsertHTMLBefore(mid, `<tr id=x><td>new<td>new row<td>1<td>2.50</tr>`)
			add = false
		default:
			_ = ed.Remove(doc.ElementByID("x"))
			add = true
		}
		cs := ed.Commit()
		doc = cs.New
		if _, err := p.Update(doc, cs); err != nil {
			b.Fatal(err)
		}
		p.Layout()
		paintFrame(b, p, l)
	}
	step()
	step()
	b.ReportAllocs()
	for b.Loop() {
		step()
	}
}
