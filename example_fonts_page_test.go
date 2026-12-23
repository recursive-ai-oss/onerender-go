package onerender_test

import (
	"fmt"
	"os"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// Text a host draws itself, such as the text of a canvas, can use the web
// fonts of the page it belongs to.
func ExamplePage_Fonts() {
	page := onerender.NewPage(onerender.Options{Width: 300, Height: 100, Resources: func(url string) ([]byte, bool) {
		b, err := os.ReadFile("testdata/fonts/Ahem.ttf") // every glyph is one em wide
		return b, err == nil && url == "square.ttf"
	}})
	doc, _ := onehtml.ParseBytes([]byte(`<style>@font-face{font-family:Square;src:url(square.ttf)}</style><p style="font-family:Square">x`))
	_ = page.LoadDocument(doc)

	canvasText := onerender.NewPage(onerender.Options{Width: 300, Height: 100, Fonts: page.Fonts()})
	text, _ := onehtml.ParseBytes([]byte(`<span id=s style="font:20px Square">label</span>`))
	_ = canvasText.LoadDocument(text)
	r, _ := canvasText.BoundingClientRect(exampleNode(canvasText, "s"))
	fmt.Println(r.W)
	// Output: 100
}
