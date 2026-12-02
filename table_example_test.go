package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A table sizes its columns from the cells' widths and shares the rest of a
// specified width among the columns that have none.
func Example_table() {
	doc, err := onehtml.ParseBytes([]byte(`<style>
 body { margin: 0 }
 table { width: 300px; border-spacing: 0; table-layout: fixed }
 td { padding: 0; height: 20px }
</style><table><tr><td id=a style="width:100px"></td><td id=b></td></tr></table>`))
	if err != nil {
		panic(err)
	}
	page := onerender.NewPage(onerender.Options{Width: 800, Height: 600})
	if err := page.LoadDocument(doc); err != nil {
		panic(err)
	}
	page.Layout()
	for n := range doc.DocumentElement().Descendants() {
		if n.Is("td") {
			r, _ := page.BoundingClientRect(page.NodeOf(n))
			fmt.Println(r)
		}
	}
	// Output:
	// {0 0 100 20}
	// {100 0 200 20}
}
