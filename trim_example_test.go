package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A page that goes idle gives back what it keeps for its next layout, and
// lays out as before when it wakes.
func ExamplePage_TrimMemory() {
	doc, _ := onehtml.ParseBytes([]byte(`<p>Hello</p>`))
	page := onerender.NewPage(onerender.Options{Width: 300, Height: 200})
	_ = page.LoadDocument(doc)
	page.Layout()
	page.TrimMemory()
	page.SetViewport(200, 200)
	page.Layout()
	fmt.Println(page.Root().W)
	// Output: 200
}
