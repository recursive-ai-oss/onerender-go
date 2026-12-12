package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A page shown on an iPhone takes the look of Safari's controls: a 20 px high
// text field and 16 px check boxes. An author's own style still wins.
func ExampleOptions_formTheme() {
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0"><input id=name><input id=agree type=checkbox>`))
	page := onerender.NewPage(onerender.Options{Width: 390, Height: 200, Fonts: exampleFonts(), FormTheme: onerender.FormThemeIOS})
	_ = page.LoadDocument(doc)
	page.Layout()
	for n := range doc.Root().Descendants() {
		if id, ok := n.Get("id"); ok {
			r, _ := page.BoundingClientRect(page.NodeOf(n))
			fmt.Println(id, r.W, r.H)
		}
	}
	// Output:
	// name 154 20
	// agree 16 16
}
