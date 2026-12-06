package pdf_test

import (
	"bytes"
	"errors"
	"fmt"
	"log"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/pdf"
)

// A display list made by hand is a page: no HTML and no fonts are involved,
// and the file is the list's rectangles as vector content.
func ExampleWriter() {
	l := onerender.NewDisplayList()
	if err := l.FillRect(1, onerender.Rect{X: 20, Y: 20, W: 100, H: 40}, onerender.SolidPaint(onerender.Color{R: 0.2, G: 0.4, B: 0.8, A: 1})); err != nil {
		log.Fatal(err)
	}

	w, err := pdf.NewWriter(pdf.Options{Metadata: pdf.Metadata{Title: "Swatch", Language: "en"}})
	if err != nil {
		log.Fatal(err)
	}
	if err := w.AddPage(l, 200, 100); err != nil {
		log.Fatal(err)
	}
	if err := w.AddBookmark("Swatch", 1, 0, 0); err != nil {
		log.Fatal(err)
	}
	var out bytes.Buffer
	res, err := w.Finish(&out)
	if err != nil {
		log.Fatal(err)
	}
	doc, _ := onepdf.OpenBytes(out.Bytes())
	fmt.Println("pages:", res.Pages, "bytes match:", res.Bytes == int64(out.Len()), "outline:", len(doc.Outline()))
	// Output: pages: 1 bytes match: true outline: 1
}

// AddRegion cuts one tall list into pages, each page with its own setup: here
// a Letter page and then a small one, from the top and the middle of the list.
func ExampleWriter_AddRegion() {
	l := onerender.NewDisplayList()
	if err := l.FillRect(1, onerender.Rect{X: 0, Y: 0, W: 300, H: 600}, onerender.SolidPaint(onerender.Color{R: 0.9, G: 0.9, B: 0.9, A: 1})); err != nil {
		log.Fatal(err)
	}
	w, err := pdf.NewWriter(pdf.Options{})
	if err != nil {
		log.Fatal(err)
	}
	if err := w.AddRegion(l, onerender.Rect{X: 0, Y: 0, W: 300, H: 300}, pdf.Letter); err != nil {
		log.Fatal(err)
	}
	small := pdf.PageSetup{Width: 320, Height: 320, Margin: [4]float64{10, 10, 10, 10}}
	if err := w.AddRegion(l, onerender.Rect{X: 0, Y: 300, W: 300, H: 300}, small); err != nil {
		log.Fatal(err)
	}
	var out bytes.Buffer
	if _, err := w.Finish(&out); err != nil {
		log.Fatal(err)
	}
	doc, _ := onepdf.OpenBytes(out.Bytes())
	for i := range doc.PageCount() {
		p, _ := doc.Page(i)
		mb := p.MediaBox()
		fmt.Println(mb.X1-mb.X0, mb.Y1-mb.Y0)
	}
	// Output:
	// 612 792
	// 240 240
}

// AddPaged writes every page of a paged document, here one made from a tree
// built with Go calls rather than HTML.
func ExampleWriter_AddPaged() {
	p := onerender.NewPage(onerender.Options{Width: 200, Height: 100, Print: true, Fonts: onerender.NewFonts()})
	tree := p.Tree()
	root := onerender.NewStyle()
	root.Display = onerender.DisplayBlock
	rootID := tree.NewElement("div", root)
	tree.SetRoot(rootID)
	for range 2 {
		box := onerender.NewStyle()
		box.Display = onerender.DisplayBlock
		box.Height = onerender.PxLength(80)
		box.BackgroundColor = onerender.Color{R: 0.8, G: 0.9, B: 1, A: 1}
		box.BreakAfter = onerender.BreakPage
		tree.AppendChild(rootID, tree.NewElement("div", box))
	}
	pd := p.Paginate(onerender.PagedOptions{Width: 200, Height: 100, MaxPages: 10})

	w, err := pdf.NewWriter(pdf.Options{Pixels: p, Untagged: true})
	if err != nil {
		log.Fatal(err)
	}
	if err := w.AddPaged(pd); err != nil {
		log.Fatal(err)
	}
	fmt.Println("pages:", w.PageCount())
	// Output: pages: 2
}

// A profile is a claim the file is checked against when it is finished. The
// claims combine, and a file that falls short is refused with ErrProfile.
func ExampleProfile() {
	w, err := pdf.NewWriter(pdf.Options{Profile: pdf.PDFUA1 | pdf.PDFA2a, Metadata: pdf.Metadata{Title: "Report"}})
	if err != nil {
		log.Fatal(err)
	}
	_, err = w.Finish(&bytes.Buffer{})
	fmt.Println(err)
	// Output: pdf: the document cannot be rendered as asked: profile not met: PDF/UA-1 and PDF/A-2a needs a document language
}

// Pages are bounded by Options.MaxPages, and a document over the bound is
// refused with an error that is both a render error and a limit error.
func ExampleErrMaxPages() {
	w, _ := pdf.NewWriter(pdf.Options{MaxPages: 1})
	l := onerender.NewDisplayList()
	_ = w.AddPage(l, 100, 100)
	err := w.AddPage(l, 100, 100)
	fmt.Println(errors.Is(err, pdf.ErrMaxPages), errors.Is(err, pdf.ErrRender), errors.Is(err, onerender.ErrLimit))
	// Output: true true true
}
