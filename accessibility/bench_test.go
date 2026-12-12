package accessibility_test

import (
	"fmt"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/accessibility"
)

// benchPage builds a page of about 1,000 elements: rows of a card list with
// backgrounds, text, links and a few controls.
func benchPage(tb testing.TB) *onerender.Page {
	var b strings.Builder
	b.WriteString(`<style>body{margin:0;font:14px "Liberation Sans"} .c{display:flex;gap:8px;padding:6px;background:#f4f4f4;border-bottom:1px solid #ddd}
.t{flex:1;color:#222} .b{background:#336699;color:#fff;padding:2px 8px;border-radius:4px} .o{opacity:.8}</style>`)
	for i := 0; i < 125; i++ {
		fmt.Fprintf(&b, `<div class="c%s"><span class=t>Row %d title <b>bold</b></span><a href="#" class=b>open</a><input value="v%d"><span>tail %d</span></div>`, map[bool]string{true: " o", false: ""}[i%7 == 0], i, i, i)
	}
	doc, err := onehtml.ParseBytes([]byte(b.String()))
	if err != nil {
		tb.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 800, Height: 600, Fonts: testFonts(tb)})
	if err := p.LoadDocument(doc); err != nil {
		tb.Fatal(err)
	}
	p.Layout()
	return p
}

func BenchmarkFromPage(b *testing.B) {
	p := benchPage(b)
	f, err := accessibility.FromPage(p, accessibility.Options{})
	if err != nil || len(f.Nodes) < 1000 {
		b.Fatalf("nodes %d, err %v", len(f.Nodes), err)
	}
	withBg := 0
	for _, n := range f.Nodes {
		if n.HasBackground {
			withBg++
		}
	}
	if withBg < 250 {
		b.Fatalf("only %d nodes have a background colour", withBg)
	}
	b.Logf("%d nodes", len(f.Nodes))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := accessibility.FromPage(p, accessibility.Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFromPageStandardStyles(b *testing.B) {
	p := benchPage(b)
	o := accessibility.Options{Styles: accessibility.StandardStyles()}
	f, err := accessibility.FromPage(p, o)
	if err != nil || len(f.Nodes) < 1000 {
		b.Fatalf("nodes %d, err %v", len(f.Nodes), err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := accessibility.FromPage(p, o); err != nil {
			b.Fatal(err)
		}
	}
}

// bigLivePage is benchPage with a live region and a labelled list in front.
func bigLivePage(tb testing.TB) *onerender.Page {
	var b strings.Builder
	b.WriteString(`<style>body{margin:0;font:14px "Liberation Sans"} .c{padding:6px;border-bottom:1px solid #ddd}</style><div id=log role=log aria-live=polite><p id=msg>ready</p></div>`)
	for i := 0; i < 1500; i++ {
		fmt.Fprintf(&b, `<div class=c><span>Row %d <b>bold</b></span> <a href="#">open</a> <span id=r%d>tail</span></div>`, i, i)
	}
	doc, err := onehtml.ParseBytes([]byte(b.String()))
	if err != nil {
		tb.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 800, Height: 600, Fonts: testFonts(tb)})
	if err := p.LoadDocument(doc); err != nil {
		tb.Fatal(err)
	}
	p.Layout()
	return p
}

// benchEdit measures the facts of a page after one edit: the edit toggles an
// attribute or the text of an element. fresh collects with FromPage, the
// other keeps an Updater.
func benchEdit(b *testing.B, text, patched bool) {
	p := bigLivePage(b)
	u := accessibility.NewUpdater(accessibility.Options{})
	if _, err := u.Facts(p); err != nil {
		b.Fatal(err)
	}
	find := func(id string) onehtml.Node {
		n, _ := findID(p.Document(), id)
		return n
	}
	i := 0
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		b.StopTimer()
		i++
		var edit onehtml.Edit
		if text {
			edit = onehtml.ReplaceText(find("msg").FirstChild(), fmt.Sprint("message ", i))
		} else {
			edit = onehtml.SetAttribute(find("r700"), "aria-label", fmt.Sprint("label ", i))
		}
		nd, cs, err := p.Document().Apply(edit)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := p.Update(nd, cs); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		var err2 error
		if patched {
			_, _, err2 = u.Update(p, cs)
		} else {
			_, err2 = accessibility.FromPage(p, accessibility.Options{})
		}
		b.StopTimer()
		if err2 != nil {
			b.Fatal(err2)
		}
	}
}

func BenchmarkFactsAfterAttributeEditFresh(b *testing.B)   { benchEdit(b, false, false) }
func BenchmarkFactsAfterAttributeEditUpdater(b *testing.B) { benchEdit(b, false, true) }
func BenchmarkFactsAfterTextEditFresh(b *testing.B)        { benchEdit(b, true, false) }
func BenchmarkFactsAfterTextEditUpdater(b *testing.B)      { benchEdit(b, true, true) }
