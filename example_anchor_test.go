package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// Anchor positioning places an absolutely positioned box against a named
// anchor: through anchor() in its insets, or in a region of the anchor's grid
// with position-area. When the box does not fit, position-try-fallbacks tries
// the next placement.
func ExamplePage_anchorPositioning() {
	doc, _ := onehtml.ParseBytes([]byte(`<html><body style="margin:0"><div style="position:relative;width:300px;height:200px">
<div style="position:absolute;left:100px;top:20px;width:40px;height:20px;anchor-name:--tip"></div>
<div id=a style="position:absolute;position-anchor:--tip;left:anchor(left);bottom:anchor(top);width:30px;height:50px;position-try-fallbacks:flip-block"></div>
<div id=b style="position:absolute;position-anchor:--tip;position-area:right center;width:10px;height:10px"></div>
</div></body></html>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300, Fonts: exampleFonts()})
	_ = page.LoadDocument(doc)
	page.Layout()
	for n := range doc.Root().Descendants() {
		if v, ok := n.Get("id"); ok {
			r, _ := page.BoundingClientRect(page.NodeOf(n))
			fmt.Printf("%s: %g %g %g %g\n", v, r.X, r.Y, r.W, r.H)
		}
	}
	// Output:
	// a: 100 40 30 50
	// b: 140 25 10 10
}
