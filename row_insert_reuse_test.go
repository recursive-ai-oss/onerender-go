package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// A row added to a long block leaves the layouts of the rows around it as
// they were: only the new row is laid out, and the rows after it move.
func TestRowInsertKeepsSiblingLayouts(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0"><style>div{height:20px;margin:0}</style><div id=o style="height:auto">`)
	for i := range 2000 {
		fmt.Fprintf(&sb, `<div>row %d</div>`, i)
	}
	sb.WriteString(`</div>`)
	doc := parseHTML(t, sb.String())
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	mid := doc.ElementByID("o").FirstChild()
	for range 1000 {
		mid = mid.NextSibling()
	}
	ed := doc.Edit()
	if err := ed.InsertHTMLBefore(mid, `<div>new</div>`); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if w := p.lctx.work; w > 20 {
		t.Fatalf("laid out %d boxes after one row was added, want only the new one", w)
	}
	fresh := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t)})
	if err := fresh.LoadDocument(cs.New); err != nil {
		t.Fatal(err)
	}
	fresh.Layout()
	if a, b := dumpGeometry(p), dumpGeometry(fresh); a != b {
		t.Fatalf("geometry differs from a fresh page\n%s", firstDiff(a, b))
	}
}
