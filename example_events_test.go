package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// Listeners run in the DOM order: capture on the way down, then the target,
// then bubbling up unless a listener stops it.
func ExamplePage_AddEventListener() {
	doc, _ := onehtml.ParseBytes([]byte(`<body><div id=outer><button id=go>Go</button></div>`))
	page := onerender.NewPage(onerender.Options{Width: 300, Height: 100})
	_ = page.LoadDocument(doc)
	page.Layout()
	byID := func(id string) onerender.NodeID {
		for n := range doc.Root().Descendants() {
			if v, ok := n.Get("id"); ok && v == id {
				return page.NodeOf(n)
			}
		}
		return onerender.NoNode
	}
	outer, btn := byID("outer"), byID("go")
	page.AddEventListener(outer, "click", func(e *onerender.Event) {
		fmt.Println("capture on outer, phase", e.Phase)
	}, onerender.ListenerOptions{Capture: true})
	page.AddEventListener(btn, "click", func(e *onerender.Event) {
		fmt.Println("at the button, phase", e.Phase)
		e.StopPropagation()
	}, onerender.ListenerOptions{})
	page.AddEventListener(outer, "click", func(e *onerender.Event) {
		fmt.Println("bubble on outer: never printed, the button stopped the event")
	}, onerender.ListenerOptions{})
	page.DispatchEvent(btn, &onerender.Event{Type: "click", Bubbles: true})
	// Output:
	// capture on outer, phase capturing
	// at the button, phase at-target
}

// Type into a text field and read the value back.
func ExamplePage_InsertText() {
	doc, _ := onehtml.ParseBytes([]byte(`<body><input id=name value="Ada"></body>`))
	page := onerender.NewPage(onerender.Options{Width: 300, Height: 100})
	_ = page.LoadDocument(doc)
	page.Layout()
	var field onerender.NodeID
	for n := range doc.Root().Descendants() {
		if n.Is("input") {
			field = page.NodeOf(n)
		}
	}
	page.Focus(field, onerender.FocusOptions{SelectAll: true})
	page.InsertText("Grace")
	st, _ := page.State(field)
	fmt.Println(st.Value)
	// Output: Grace
}
