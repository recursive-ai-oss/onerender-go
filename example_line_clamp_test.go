package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts"
)

// line-clamp ends a block after a number of lines, and text-box-trim cuts the
// empty space the line height leaves above the first line and below the last.
func ExamplePage_lineClampAndTextBoxTrim() {
	doc, _ := onehtml.ParseBytes([]byte(`<html><body style="margin:0;font:16px/40px 'Liberation Sans';white-space:pre">
<div id=a style="line-clamp:2">one
two
three
four</div>
<div id=b style="text-box:trim-both text">one</div></body></html>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300})
	_ = page.LoadDocument(doc)
	page.Layout()
	for n := range doc.Root().Descendants() {
		if v, ok := n.Get("id"); ok {
			r, _ := page.BoundingClientRect(page.NodeOf(n))
			fmt.Printf("%s: height %g\n", v, r.H)
		}
	}
	// Output:
	// a: height 80
	// b: height 17
}
