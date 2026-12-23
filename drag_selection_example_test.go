package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/defaultfonts"
)

// A host hands a drag of selected text to the window system and reports how
// it ended. A move takes the text out of the field.
func ExamplePage_FinishDrag() {
	doc, err := onehtml.ParseBytes([]byte(`<input id=i value="drag me away">`))
	if err != nil {
		panic(err)
	}
	fonts := &onerender.Fonts{}
	if _, err := fonts.AddPackage(defaultfonts.Package()); err != nil {
		panic(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 300, Height: 100, Fonts: fonts})
	if err := p.LoadDocument(doc); err != nil {
		panic(err)
	}
	field := p.NodeOf(doc.ElementByID("i"))
	p.Focus(field, onerender.FocusOptions{})
	p.SetSelectionRange(field, 0, 5, false) // "drag "

	box, _ := p.BoundingClientRect(field)
	x, y := box.X+8, box.Y+box.H/2
	p.Pointer(onerender.PointerInput{Action: onerender.PointerDown, X: x, Y: y})
	p.Pointer(onerender.PointerInput{Action: onerender.PointerMove, X: x + 40, Y: y})
	if p.IsExternalDrag() {
		// Start the system's drag here, with the data of the dragstart
		// event; when it is over, say what it did.
		p.FinishDrag("move")
	}
	state, _ := p.State(field)
	fmt.Printf("%q\n", state.Value)
	// Output: "me away"
}
