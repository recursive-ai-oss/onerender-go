package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onerender"
)

// Build a styled tree in code, with no HTML: a card with a title, a text field
// and a checkbox. The tree has no user-agent style sheet, so display is
// declared where it matters.
func ExampleBuilder() {
	b := onerender.NewBuilder(onerender.Options{Width: 300, Height: 200})
	root, _ := b.AddRoot("html")
	b.SetProperty(root, "display", "block")
	card, _ := b.AddElement(root, "div")
	var d onerender.Declaration
	d.Set("display", "block")
	d.SetPx("width", 200)
	d.SetPx("padding", 10)
	b.SetDeclaration(card, d)

	field, _ := b.AddElement(card, "input")
	b.SetControl(field, onerender.Control{Kind: onerender.ControlTextField})
	b.SetProperty(field, "display", "block")
	b.SetProperty(field, "box-sizing", "border-box")
	b.SetProperty(field, "width", "100%")
	b.SetProperty(field, "height", "24px")
	box, _ := b.AddElement(card, "input")
	b.SetControl(box, onerender.Control{Kind: onerender.ControlCheckbox, States: onerender.ControlChecked})
	b.SetProperty(box, "display", "block")

	if _, err := b.Flush(); err != nil {
		panic(err)
	}
	page := b.Page()
	for _, n := range []onerender.BuildNode{card, field, box} {
		r, _ := page.BoundingClientRect(b.NodeID(n))
		fmt.Println(b.Tag(n), r)
	}

	// An edit changes one property; Flush lays out only what it touched.
	b.SetProperty(card, "width", "120px")
	_, _ = b.Flush()
	r, _ := page.BoundingClientRect(b.NodeID(field))
	fmt.Println("field after resize:", r)
	// Output:
	// div {0 0 220 63}
	// input {10 10 200 24}
	// input {14 37 13 13}
	// field after resize: {10 10 120 24}
}

// Edit a declaration in place, then tell the builder the node changed.
func ExampleBuilder_EditDeclaration() {
	b := onerender.NewBuilder(onerender.Options{Width: 300, Height: 200})
	root, _ := b.AddRoot("html")
	b.SetProperty(root, "display", "block")
	n, _ := b.AddElement(root, "div")
	b.SetProperty(n, "display", "block")
	b.SetProperty(n, "height", "10px")
	_, _ = b.Flush()
	b.EditDeclaration(n, func(d *onerender.Declaration) { d.Set("height", "40px") })
	_, _ = b.Flush()
	r, _ := b.Page().BoundingClientRect(b.NodeID(n))
	fmt.Println(r.H)
	// Output: 40
}
