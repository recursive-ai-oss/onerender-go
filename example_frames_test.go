package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A point inside an iframe's content box is hit-tested in the nested
// document; the nested page answers queries about the element it found, and
// ClientToRoot maps its coordinates back to the embedder's.
func ExampleHitResult_nestedDocument() {
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0"><h1 style="margin:0;height:40px">Title</h1>` +
		`<iframe style="display:block;border:0;width:200px;height:100px" srcdoc="<body style='margin:0'><button id=b style='width:80px;height:30px'>Go</button>"></iframe>`))
	page := onerender.NewPage(onerender.Options{Width: 300, Height: 200})
	_ = page.LoadDocument(doc)

	res, _ := page.HitTest(10, 50)
	inner := res.Document // the nested page; nil for a point in the embedder's own document
	fmt.Println("in a nested document:", inner != nil, "tag:", inner.Tag(res.Element))
	fmt.Println("local point:", res.LocalX, res.LocalY)
	x, y := inner.ClientToRoot(res.LocalX, res.LocalY)
	fmt.Println("in the embedder:", x, y)

	res, _ = page.HitTest(10, 10)
	fmt.Println("above the frame:", res.Document == nil, page.Tag(res.Element))
	// Output:
	// in a nested document: true tag: button
	// local point: 10 10
	// in the embedder: 10 50
	// above the frame: true h1
}
