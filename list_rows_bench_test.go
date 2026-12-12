package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// BenchmarkListRowInsertDelete adds a row to the middle of a long list and
// takes it out again, running the whole frame (update, layout, paint) after
// each. Rows that are list items renumber every row after them; plain blocks
// do not.
func BenchmarkListRowInsertDelete(b *testing.B) {
	for _, n := range []int{1000, 20000} {
		for _, tag := range []string{"li", "div"} {
			b.Run(fmt.Sprintf("%s/rows=%d", tag, n), func(b *testing.B) { listRowsBench(b, tag, n) })
		}
	}
}

func listRowsBench(b *testing.B, tag string, n int) {
	var sb strings.Builder
	fmt.Fprintf(&sb, `<!doctype html><body style="margin:0"><style>%s{height:20px;margin:0}</style><div id=o>`, tag)
	for i := range n {
		fmt.Fprintf(&sb, `<%s>row %d</%s>`, tag, i, tag)
	}
	sb.WriteString(`</div>`)
	doc := parseHTML(b, sb.String())
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(b)})
	if err := p.LoadDocument(doc); err != nil {
		b.Fatal(err)
	}
	p.Layout()
	l := NewDisplayList()
	paintFrame(b, p, l)
	add := true
	step := func() {
		ol := doc.ElementByID("o")
		mid := ol.FirstChild()
		for range n / 2 {
			mid = mid.NextSibling()
		}
		ed := doc.Edit()
		if add {
			_ = ed.InsertHTMLBefore(mid, fmt.Sprintf(`<%s id=x>new row</%s>`, tag, tag))
		} else {
			_ = ed.Remove(doc.ElementByID("x"))
		}
		add = !add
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
	fp := p.fullPaints
	i := 0
	for b.Loop() {
		step()
		i++
	}
	b.ReportMetric(float64(p.fullPaints-fp)/float64(max(i, 1)), "fullpaints/op")
}
