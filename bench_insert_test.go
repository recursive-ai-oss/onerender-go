package onerender

import (
	"fmt"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// BenchmarkFrameListInsert measures a frame after an item is inserted into a
// list of 1,500 items on a page: the document edit, the update, layout and the
// display-list repaint. The removal that restores the list is not timed.
func BenchmarkFrameListInsert(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`<style>body{margin:0;font:14px "Liberation Sans"}li{padding:4px;border-bottom:1px solid #ddd}</style><ul id=u>`)
	for i := 0; i < 1500; i++ {
		fmt.Fprintf(&sb, `<li id=i%d>Item %d <b>bold</b> <a href="#">open</a></li>`, i, i)
	}
	sb.WriteString(`</ul>`)
	doc := parseHTML(b, sb.String())
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(b)})
	if err := p.LoadDocument(doc); err != nil {
		b.Fatal(err)
	}
	l := NewDisplayList()
	paintFrame(b, p, l)
	find := func(id string) onehtml.Node {
		for n := range p.Document().Root().Descendants() {
			if v, ok := n.Get("id"); ok && v == id {
				return n
			}
		}
		b.Fatal("no element", id)
		return onehtml.Node{}
	}
	apply := func(e onehtml.Edit) {
		nd, cs, err := p.Document().Apply(e)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := p.Update(nd, cs); err != nil {
			b.Fatal(err)
		}
		paintFrame(b, p, l)
	}
	b.ReportAllocs()
	b.ResetTimer()
	b.StopTimer()
	for range b.N {
		b.StartTimer()
		apply(onehtml.InsertHTMLAfter(find("i700"), `<li id=new>New item</li>`))
		b.StopTimer()
		apply(onehtml.RemoveNode(find("new")))
	}
}
