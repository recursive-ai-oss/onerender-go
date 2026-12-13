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
	// name 142.953515625 20
	// agree 16 16
}

// A host that shows its own date picker, as a phone does, answers the request
// a tap on an Android date field makes; the page commits the pick as the
// user's choice.
func ExamplePage_SetDateTimePicker() {
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0"><input id=when type=date value=2026-12-12>`))
	page := onerender.NewPage(onerender.Options{Width: 390, Height: 200, Fonts: exampleFonts(), FormTheme: onerender.FormThemeAndroid})
	_ = page.LoadDocument(doc)
	page.Layout()
	page.SetDateTimePicker(func(r onerender.DateTimeRequest) (string, bool) {
		fmt.Println("asked for a", r.Type, "starting at", r.Value)
		return "2027-01-02", true
	})
	for n := range doc.Root().Descendants() {
		if id, _ := n.Get("id"); id == "when" {
			page.AddEventListener(page.NodeOf(n), "change", func(e *onerender.Event) { fmt.Println("change") }, onerender.ListenerOptions{})
		}
	}
	page.Pointer(onerender.PointerInput{Action: onerender.PointerDown, X: 20, Y: 10})
	page.Pointer(onerender.PointerInput{Action: onerender.PointerUp, X: 20, Y: 10})
	// Output:
	// asked for a date starting at 2026-12-12
	// change
}
