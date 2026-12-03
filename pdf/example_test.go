package pdf_test

import (
	"bytes"
	"fmt"
	"log"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender/pdf"
)

// A page of HTML and CSS becomes a tagged PDF in one call. The README leads
// with this code.
func ExampleHTML() {
	const html = `<html lang="en"><title>Invoice 17</title>
<h1>Invoice 17</h1>
<p>Total due: <b>$42</b>. Pay at <a href="https://example.com/pay">the payment page</a>.</p>`
	const css = `body { font: 16px "Liberation Sans"; margin: 2em } h1 { color: #36c }`

	var out bytes.Buffer
	res, err := pdf.HTML(&out, html, css, pdf.Options{Page: pdf.Letter})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("pages:", res.Pages)

	doc, _ := onepdf.OpenBytes(out.Bytes())
	fmt.Println("tagged:", doc.IsTagged(), "language:", doc.Language())
	// Output:
	// pages: 1
	// tagged: true language: en
}
