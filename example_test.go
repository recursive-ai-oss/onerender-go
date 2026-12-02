package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// Load HTML, lay it out and ask where an element went.
func Example() {
	doc, err := onehtml.ParseBytes([]byte(`<style>
 body { margin: 0 }
 #card { width: 50%; margin: 10px auto; padding: 5px; height: 40px }
</style><div id=card></div>`))
	if err != nil {
		panic(err)
	}
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300})
	if err := page.LoadDocument(doc); err != nil {
		panic(err)
	}
	page.Layout()
	card := page.NodeOf(doc.DocumentElement().LastChild().FirstChild())
	r, ok := page.BoundingClientRect(card)
	fmt.Println(ok, r)
	// Output: true {95 10 210 50}
}

// Edit the document, bring the page up to date, and hit test.
func ExamplePage_Update() {
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0"><div id=a style="height:50px"></div><div id=b style="height:50px"></div>`))
	page := onerender.NewPage(onerender.Options{Width: 200, Height: 200})
	_ = page.LoadDocument(doc)
	page.Layout()
	name := func(x, y float64) string {
		v, _ := page.Tree().Attr(page.ElementFromPoint(x, y), "id")
		return v
	}
	fmt.Println("before:", name(10, 60))

	// Grow #a: the change set tells the page what to restyle and lay out.
	a := doc.DocumentElement().LastChild().FirstChild()
	ed := doc.Edit()
	_ = ed.SetStyle(a, "height", "80px", false)
	cs := ed.Commit()
	if err := page.Update(cs.New, cs); err != nil {
		panic(err)
	}
	page.Layout()
	fmt.Println("after:", name(10, 60), name(10, 100))
	// Output:
	// before: b
	// after: a b
}

// Build a tree with Go calls instead of HTML.
func ExampleTree() {
	page := onerender.NewPage(onerender.Options{Width: 300, Height: 200})
	tree := page.Tree()

	root := onerender.NewStyle()
	root.Display = onerender.DisplayBlock
	rootID := tree.NewElement("div", root)
	tree.SetRoot(rootID)

	box := onerender.NewStyle()
	box.Display = onerender.DisplayBlock
	box.Width = onerender.PxLength(120)
	box.Height = onerender.PxLength(30)
	box.Margin[3] = onerender.PxLength(15)
	boxID := tree.NewElement("div", box)
	tree.AppendChild(rootID, boxID)

	page.Layout()
	r, _ := page.BoundingClientRect(boxID)
	fmt.Println(r)
	// Output: {15 0 120 30}
}

// ParseLength reads a computed length as getComputedStyle writes it.
func ExampleParseLength() {
	l, _ := onerender.ParseLength("calc(50% - 10px)")
	fmt.Println(l.Resolve(200))
	// Output: 90
}
