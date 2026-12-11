package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// The host gives env() its values and changes them in place when, say, a
// keyboard opens; only elements that read env() are styled again.
func ExamplePage_SetEnvironment() {
	page := onerender.NewPage(onerender.Options{Width: 200, Height: 100, Fonts: exampleFonts(),
		Environment: map[string]string{"safe-area-inset-bottom": "13px"}})
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0"><div id=bar style="height:20px;padding-bottom:env(safe-area-inset-bottom)"></div><p id=p>x</p>`))
	_ = page.LoadDocument(doc)
	bar := exampleNode(page, "bar")
	page.Layout()
	fmt.Println(page.Rects(bar)[0].H)
	fmt.Println(page.SetEnvironment(map[string]string{"safe-area-inset-bottom": "13px", "keyboard-inset-bottom": "280px"}))
	fmt.Println(page.SetEnvironment(map[string]string{"safe-area-inset-bottom": "0px"}))
	page.Layout()
	fmt.Println(page.Rects(bar)[0].H)
	// Output:
	// 33
	// false
	// true
	// 20
}
