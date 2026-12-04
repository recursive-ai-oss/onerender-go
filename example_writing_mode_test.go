package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// Vertical text: with writing-mode: vertical-rl on the root, blocks stack from
// the right edge of the viewport and lines run down it. Geometry and hit
// testing answer in physical coordinates, so a host reads the boxes as it sees
// them.
func ExamplePage_verticalWriting() {
	doc, _ := onehtml.ParseBytes([]byte(`<html style="writing-mode:vertical-rl"><body style="margin:0">
<div id=a style="width:30px;height:100px"></div>
<div id=b style="width:20px"></div></body></html>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300})
	_ = page.LoadDocument(doc)
	page.Layout()
	ids := map[string]onerender.NodeID{}
	for _, name := range []string{"a", "b"} {
		for n := range doc.Root().Descendants() {
			if v, ok := n.Get("id"); ok && v == name {
				ids[name] = page.NodeOf(n)
			}
		}
		r, _ := page.BoundingClientRect(ids[name])
		fmt.Printf("%s: x=%g y=%g w=%g h=%g\n", name, r.X, r.Y, r.W, r.H)
	}
	hit, _ := page.HitTest(380, 50)
	fmt.Println("point on the right is over a:", hit.Element == ids["a"])
	// Output:
	// a: x=370 y=0 w=30 h=100
	// b: x=350 y=0 w=20 h=300
	// point on the right is over a: true
}
