package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// Motion path: offset-path puts a box on a path, offset-distance says how far
// along it, and the box turns to follow the path with offset-rotate. The
// boxes' geometry and hit testing include that offset transform, and
// offset-distance animates on the host's clock.
func ExamplePage_motionPath() {
	doc, _ := onehtml.ParseBytes([]byte(`<html><style>
body{margin:0}
@keyframes go{to{offset-distance:100px}}
#b{position:absolute;left:100px;top:100px;width:50px;height:20px;
offset-path:ray(90deg);offset-position:auto;offset-anchor:left top;offset-rotate:0deg;
animation:go 1s linear both}</style><body><div id=b></div></body></html>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300})
	_ = page.LoadDocument(doc)
	var b onerender.NodeID
	for n := range doc.Root().Descendants() {
		if v, ok := n.Get("id"); ok && v == "b" {
			b = page.NodeOf(n)
		}
	}
	for _, ms := range []float64{0, 500, 1000} {
		page.SetTime(ms)
		page.Layout()
		r, _ := page.BoundingClientRect(b)
		fmt.Printf("t=%gms: x=%g y=%g\n", ms, r.X, r.Y)
	}
	// Output:
	// t=0ms: x=100 y=100
	// t=500ms: x=150 y=100
	// t=1000ms: x=200 y=100
}
