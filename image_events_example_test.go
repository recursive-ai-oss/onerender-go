package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A listener added after loading hears how each picture fared at the next
// frame.
func ExamplePage_ImageState() {
	p := onerender.NewPage(onerender.Options{Width: 200, Height: 100})
	doc, err := onehtml.ParseBytes([]byte(`<img src="gone.png" alt="a chart">`))
	if err != nil {
		panic(err)
	}
	if err := p.LoadDocument(doc); err != nil {
		panic(err)
	}
	n, err := doc.SelectFirst("img")
	if err != nil {
		panic(err)
	}
	img := p.NodeOf(n)
	p.AddEventListener(img, onerender.EventError, func(e *onerender.Event) {
		s, _ := p.ImageState(e.Target)
		fmt.Println(e.Type, s.Complete, s.NaturalWidth, s.CurrentSrc)
	}, onerender.ListenerOptions{})
	p.Frame()
	// Output: error true 0 gone.png
}
