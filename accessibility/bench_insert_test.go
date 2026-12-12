package accessibility_test

import (
	"fmt"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/accessibility"
)

// BenchmarkFactsAfterTableRowInsertUpdater measures the facts of a
// 1,500-row table after a row is inserted: the edit and the page update run
// outside the timer, the Updater's patch inside it.
func BenchmarkFactsAfterTableRowInsertUpdater(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`<style>body{margin:0;font:14px "Liberation Sans"}td{padding:4px}</style><table id=t><tbody id=tb>`)
	for i := 0; i < 1500; i++ {
		fmt.Fprintf(&sb, `<tr id=r%d><td>Row %d</td><td><a href="#">open</a></td><td>tail</td></tr>`, i, i)
	}
	sb.WriteString(`</tbody></table>`)
	doc, err := onehtml.ParseBytes([]byte(sb.String()))
	if err != nil {
		b.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 800, Height: 600, Fonts: testFonts(b)})
	if err := p.LoadDocument(doc); err != nil {
		b.Fatal(err)
	}
	p.Layout()
	u := accessibility.NewUpdater(accessibility.Options{})
	if _, err := u.Facts(p); err != nil {
		b.Fatal(err)
	}
	find := func(id string) onehtml.Node {
		n, _ := findID(p.Document(), id)
		return n
	}
	apply := func(e onehtml.Edit, timed bool) {
		nd, cs, err := p.Document().Apply(e)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := p.Update(nd, cs); err != nil {
			b.Fatal(err)
		}
		if timed {
			b.StartTimer()
		}
		if _, _, err := u.Update(p, cs); err != nil {
			b.Fatal(err)
		}
		if timed {
			b.StopTimer()
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	b.StopTimer()
	for range b.N {
		apply(onehtml.InsertHTMLAfter(find("r700"), `<tr id=new><td>New</td><td>x</td><td>y</td></tr>`), true)
		apply(onehtml.RemoveNode(find("new")), false)
	}
}
