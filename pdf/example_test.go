package pdf_test

import (
	"bytes"
	"fmt"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender/pdf"
)

// A page of HTML and CSS becomes a tagged PDF in one call.
func ExampleHTML() {
	var out bytes.Buffer
	res, err := pdf.HTML(&out, `<html lang="en"><title>Invoice</title>
<h1>Invoice 17</h1><p>Total due: <b>$42</b>. See <a href="https://example.com/pay">payment page</a>.</p>`,
		`body{font:16px "Liberation Sans"}`, pdf.Options{Page: pdf.Letter})
	if err != nil {
		fmt.Println(err)
		return
	}
	doc, _ := onepdf.OpenBytes(out.Bytes())
	fmt.Println("pages:", res.Pages, "tagged:", doc.IsTagged(), "language:", doc.Language())
	// Output: pages: 1 tagged: true language: en
}
