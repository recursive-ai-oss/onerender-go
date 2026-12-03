package accessibility_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/accessibility"
	"recursiveai.org/go/onerender/defaultfonts"
)

// Lay a page out, then read what a contrast checker needs: where the text
// is, what colour lies behind it, and the colour of the text itself.
func ExampleFromPage() {
	doc, _ := onehtml.ParseBytes([]byte(`<style>
 body { margin: 0; font: 16px "Liberation Sans" }
 p { margin: 0; padding: 4px; background: #336699; color: #fff }
</style><p id=note>white on blue</p>`))
	fonts := &onerender.Fonts{}
	_, _ = fonts.AddPackage(defaultfonts.Package())
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 200, Fonts: fonts})
	_ = page.LoadDocument(doc)

	facts, err := accessibility.FromPage(page, accessibility.Options{Styles: []string{"color"}})
	if err != nil {
		panic(err)
	}
	for _, n := range facts.Nodes {
		if n.Kind == accessibility.KindElement && n.HasText {
			fmt.Println(n.Tag, n.Box.W, n.Box.H)
			fmt.Println("behind the text:", accessibility.FormatRGB(n.Background), "opacity", n.TextOpacity)
			fmt.Println("text colour:", n.Styles["color"])
		}
	}
	// Output:
	// p 400 26
	// behind the text: rgb(51, 102, 153) opacity 1
	// text colour: rgb(255, 255, 255)
}

// FromHTML is the shortest route from markup to facts.
func ExampleFromHTML() {
	facts, err := accessibility.FromHTML(`<body style="margin:0"><div style="width:120px;height:30px;position:relative;background:#eee"></div>`, "",
		accessibility.Options{Page: onerender.Options{Width: 300, Height: 100}})
	if err != nil {
		panic(err)
	}
	for _, n := range facts.Nodes {
		if n.Kind == accessibility.KindElement && n.HasBox {
			fmt.Println(n.Tag, n.Box, "paint order", n.PaintOrder, "stacking", n.Stacking)
		}
	}
	// Output:
	// html {0 0 300 30} paint order 1 stacking true
	// body {0 0 300 30} paint order 1 stacking false
	// div {0 0 120 30} paint order 2 stacking false
}
