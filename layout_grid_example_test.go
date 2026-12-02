package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A subgrid shares the tracks of its parent grid, so its items line up with
// the parent's columns.
func Example_subgrid() {
	doc, _ := onehtml.ParseBytes([]byte(`<style>
 body { margin: 0 }
 #g { display: grid; width: 300px; grid-template-columns: 50px 1fr 100px; gap: 10px }
 #s { display: grid; grid-column: 2 / 4; grid-template-columns: subgrid }
 #s div { height: 20px }
</style><div id=g><div id=s><div id=a></div><div id=b></div></div></div>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300})
	_ = page.LoadDocument(doc)
	page.Layout()
	for _, id := range []string{"a", "b"} {
		for n := range doc.DocumentElement().Descendants() {
			if v, ok := n.Attribute("id"); ok && v.Value() == id {
				r, _ := page.BoundingClientRect(page.NodeOf(n))
				fmt.Println(id, r)
			}
		}
	}
	// Output:
	// a {60 0 130 20}
	// b {200 0 100 20}
}
