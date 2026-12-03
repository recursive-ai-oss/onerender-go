package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// Paginate a document: the @page rule sets the page size and margins, a
// margin box numbers the pages.
func ExamplePage_Paginate() {
	doc, err := onehtml.ParseBytes([]byte(`<style>
 html, body { margin: 0 }
 @page { size: 300px 200px; margin: 20px; @bottom-center { content: counter(page) " / " counter(pages) } }
</style>
<div style="height:150px;break-inside:avoid"></div><div style="height:150px;break-inside:avoid"></div>`))
	if err != nil {
		panic(err)
	}
	page := onerender.NewPage(onerender.Options{Width: 260, Height: 160, Print: true})
	if err := page.LoadDocument(doc); err != nil {
		panic(err)
	}
	pages := page.Paginate(onerender.PagedOptions{Width: 300, Height: 200})
	for _, pb := range pages.Pages {
		fmt.Println(pb.Size, pb.Area, len(pb.MarginBoxes))
	}
	// Output:
	// [300 200] {20 20 260 160} 1
	// [300 200] {20 20 260 160} 1
}

// Paint each page of a paginated document into a display list. The list is in
// the page's own coordinates and holds the page background, the margin boxes
// and the page's share of the content.
func ExamplePagedDocument_PaintPage() {
	doc, err := onehtml.ParseBytes([]byte(`<style>
 html, body { margin: 0 }
 @page { size: 300px 200px; margin: 20px; background: #eeeeee }
</style>
<div style="height:150px;background:#ccffcc;break-inside:avoid"></div><div style="height:150px;background:#ccccff;break-inside:avoid"></div>`))
	if err != nil {
		panic(err)
	}
	page := onerender.NewPage(onerender.Options{Width: 260, Height: 160, Print: true})
	if err := page.LoadDocument(doc); err != nil {
		panic(err)
	}
	pages := page.Paginate(onerender.PagedOptions{Width: 300, Height: 200})
	list := onerender.NewDisplayList()
	for i := range pages.Pages {
		if err := pages.PaintPage(list, i, onerender.PaintOptions{}); err != nil {
			panic(err)
		}
		fmt.Println("page", i+1, "items:", list.Len())
	}
	if err := pages.PaintPage(list, 5, onerender.PaintOptions{}); err != nil {
		fmt.Println(err)
	}
	// Output:
	// page 1 items: 4
	// page 2 items: 4
	// onerender: no such page
}
