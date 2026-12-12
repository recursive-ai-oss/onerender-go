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
	facts, err := accessibility.FromHTML(`<!DOCTYPE html><body style="margin:0"><div style="width:120px;height:30px;position:relative;background:#eee"></div>`, "",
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

// A host that paints its own list gives it to FromLayout, which reads the
// page and the list and changes neither.
func ExampleFromLayout() {
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0"><p style="margin:0;width:90px;height:20px;background:#fc0">x</p>`))
	page := onerender.NewPage(onerender.Options{Width: 200, Height: 100})
	_ = page.LoadDocument(doc)
	list := onerender.NewDisplayList()
	if err := page.Paint(list, onerender.PaintOptions{}); err != nil {
		panic(err)
	}
	facts, err := accessibility.FromLayout(page, list, accessibility.Options{})
	if err != nil {
		panic(err)
	}
	for _, n := range facts.Nodes {
		if n.Kind == accessibility.KindElement && n.Tag == "p" {
			fmt.Println(n.Tag, n.Box, accessibility.FormatRGB(n.Background))
		}
	}
	// Output: p {0 0 90 20} rgb(255, 204, 0)
}

// An Updater keeps the accessibility tree between edits: after the host
// edits the page, the tree is patched and the changes come back as records.
func ExampleUpdater() {
	doc, _ := onehtml.ParseBytes([]byte(`<div id=log role=log><p id=m>one</p></div>`))
	fonts := &onerender.Fonts{}
	_, _ = fonts.AddPackage(defaultfonts.Package())
	page := onerender.NewPage(onerender.Options{Width: 300, Height: 100, Fonts: fonts})
	_ = page.LoadDocument(doc)

	u := accessibility.NewUpdater(accessibility.Options{})
	if _, err := u.Facts(page); err != nil {
		panic(err)
	}

	var target onehtml.Node
	for n := range page.Document().Root().Descendants() {
		if v, _ := n.Get("id"); v == "m" {
			target = n
		}
	}
	edited, cs, err := page.Document().Apply(onehtml.SetAttribute(target, "aria-label", "first"))
	if err != nil {
		panic(err)
	}
	if _, err := page.Update(edited, cs); err != nil {
		panic(err)
	}
	facts, changes, err := u.Update(page, cs)
	if err != nil {
		panic(err)
	}
	fmt.Println("nodes:", len(facts.Nodes), "patched:", u.Tree().UpdateInfo().Incremental)
	fmt.Println("nodes whose facts changed:", len(changes.Changed))
	// Output:
	// nodes: 6 patched: true
	// nodes whose facts changed: 1
}
