package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A flex row shares its free space by the items' grow factors, and
// justify-content places what is left.
func Example_flexbox() {
	doc, _ := onehtml.ParseBytes([]byte(`<style>
 body { margin: 0 }
 #bar { display: flex; width: 310px; gap: 10px }
 #bar div { height: 20px }
</style><div id=bar><div id=a style="width:50px"></div><div id=b style="flex:1"></div><div id=c style="flex:2"></div></div>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300})
	_ = page.LoadDocument(doc)
	page.Layout()
	for _, id := range []string{"a", "b", "c"} {
		for n := range doc.DocumentElement().Descendants() {
			if v, ok := n.Attribute("id"); ok && v.Value() == id {
				r, _ := page.BoundingClientRect(page.NodeOf(n))
				fmt.Println(id, r)
			}
		}
	}
	// Output:
	// a {0 0 50 20}
	// b {60 0 80 20}
	// c {150 0 160 20}
}
