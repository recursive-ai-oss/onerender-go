package onerender_test

import (
	"fmt"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// ExamplePage_ExecCommand formats the selection of an editing host as
// document.execCommand does and undoes it.
func ExamplePage_ExecCommand() {
	doc, _ := onehtml.Parse(strings.NewReader(`<body><div id=e contenteditable><p>one two</p></div>`))
	p := onerender.NewPage(onerender.Options{Width: 300, Height: 100})
	_ = p.LoadDocument(doc)
	p.Layout()
	host := p.EditingHost(p.NodeOf(doc.ElementByID("e")))
	p.Focus(host, onerender.FocusOptions{})
	text := p.NodeOf(doc.ElementByID("e").FirstChild().FirstChild())
	p.SetSelection(onerender.TextPosition{Node: text, Offset: 0}, onerender.TextPosition{Node: text, Offset: 3})

	fmt.Println(p.ExecCommand("bold", ""), p.DOMNode(host).InnerHTML(), p.QueryCommandState("bold"))
	fmt.Println(p.CanUndo(), p.ExecCommand("undo", ""), p.DOMNode(host).InnerHTML())
	// Output:
	// true <p><b>one</b> two</p> true
	// true true <p>one two</p>
}

// ExamplePage_NewResizeObserver reports an element's size once, and again
// only after it changes.
func ExamplePage_NewResizeObserver() {
	doc, _ := onehtml.Parse(strings.NewReader(`<body style="margin:0"><div id=a style="width:50%;height:20px;padding:5px">`))
	p := onerender.NewPage(onerender.Options{Width: 200, Height: 100})
	_ = p.LoadDocument(doc)
	a := p.NodeOf(doc.ElementByID("a"))
	o := p.NewResizeObserver()
	o.Observe(a, onerender.ResizeBorderBox)
	fmt.Println(o.Poll()[0].Width, len(o.Poll()))
	p.Resize(400, 100, 1)
	fmt.Println(o.Poll()[0].Width)
	// Output:
	// 110 0
	// 210
}

// ExamplePage_DocumentFonts lists the @font-face rules of a page with their
// status.
func ExamplePage_DocumentFonts() {
	doc, _ := onehtml.Parse(strings.NewReader(`<style>@font-face{font-family:Kit;src:url(kit.ttf);font-weight:700}</style><p>text`))
	p := onerender.NewPage(onerender.Options{Width: 200, Height: 100})
	_ = p.LoadDocument(doc)
	for _, f := range p.DocumentFonts() {
		fmt.Println(f.ID(), f.Status)
	}
	// Output:
	// Kit#700#normal#U+0-10FFFF unloaded
}

// ExamplePage_NewDocumentTimeline shows a timeline behind the page's by its
// origin.
func ExamplePage_NewDocumentTimeline() {
	p := onerender.NewPage(onerender.Options{Width: 10, Height: 10})
	p.SetTime(1000)
	tl := p.NewDocumentTimeline(250)
	fmt.Println(tl.CurrentTime(), tl.Behind())
	// Output: 750 250
}
