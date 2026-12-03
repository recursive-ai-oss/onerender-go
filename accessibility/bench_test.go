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
