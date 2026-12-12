package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// BenchmarkScrollerRowGrows changes the text of a row inside a long scroll
// container so that it takes another line, which changes what the container
// holds and so its scroll range and bar, and runs the frame.
func BenchmarkScrollerRowGrows(b *testing.B) {
	for _, n := range []int{1000, 20000} {
		b.Run(fmt.Sprintf("rows=%d", n), func(b *testing.B) {
			var sb strings.Builder
			sb.WriteString(`<!doctype html><body style="margin:0"><div id=s style="height:400px;width:300px;overflow:auto">`)
			for i := range n {
				fmt.Fprintf(&sb, `<div id=r%d>row %d</div>`, i, i)
			}
			sb.WriteString(`</div><p>after</p>`)
			doc := parseHTML(b, sb.String())
			p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(b)})
			if err := p.LoadDocument(doc); err != nil {
				b.Fatal(err)
			}
			p.Layout()
			l := NewDisplayList()
			paintFrame(b, p, l)
			long := strings.Repeat("word ", 120)
			flip := false
			step := func() {
				txt := doc.ElementByID("r3").FirstChild()
				ed := doc.Edit()
				if flip {
					_ = ed.ReplaceText(txt, "row 3")
				} else {
					_ = ed.ReplaceText(txt, long)
				}
				flip = !flip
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
			fp, i := p.fullPaints, 0
			for b.Loop() {
				step()
				i++
			}
			b.ReportMetric(float64(p.fullPaints-fp)/float64(max(i, 1)), "fullpaints/op")
		})
	}
}
