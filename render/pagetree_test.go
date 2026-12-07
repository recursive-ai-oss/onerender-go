package render_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender/pdf"
	"recursiveai.org/go/onerender/render"
)

// leaves counts the pages below a page tree node and checks each /Pages
// node's /Count against them (ISO 32000-1 section 7.7.3.2).
func leaves(t *testing.T, d *onepdf.Document, n *onepdf.Dict) int {
	t.Helper()
	if typ, _ := n.Name("Type"); typ == "Page" {
		return 1
	}
	kids := n.Array("Kids")
	if kids == nil {
		t.Fatal("/Pages node without /Kids")
	}
	total := 0
	for i := range kids.Len() {
		k, _ := d.Resolve(kids.Get(i)).(*onepdf.Dict)
		if k == nil {
			t.Fatalf("/Kids[%d] is not a dictionary", i)
		}
		total += leaves(t, d, k)
	}
	if c, ok := n.Int("Count"); !ok || int(c) != total {
		t.Fatalf("/Count = %d (present %v), want %d", c, ok, total)
	}
	return total
}

// The one-call PDF has a page tree whose /Count is its page count, for one
// page, for a paginated document and with options.
func TestPDFPageTreeCount(t *testing.T) {
	tall := strings.Repeat(`<p style="height:300px">row</p>`, 12)
	cases := []struct {
		name, html, css string
		po              render.PDFOptions
		min             int
	}{
		{"one", `<html lang="en"><title>Invoice</title><h1>Invoice</h1><p>Total</p>`, "", render.PDFOptions{File: pdf.Options{Page: pdf.Letter}}, 1},
		{"many", tall, "", render.PDFOptions{File: pdf.Options{Page: pdf.A4}}, 3},
		{"empty", "", "", render.PDFOptions{}, 1},
		{"untagged", tall, "", render.PDFOptions{File: pdf.Options{Untagged: true, Uncompressed: true}}, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, res, err := render.PDFBytes(c.html, c.css, render.Options{}, c.po)
			if err != nil {
				t.Fatal(err)
			}
			d, err := onepdf.OpenBytes(b)
			if err != nil {
				t.Fatal(err)
			}
			n := leaves(t, d, d.Catalog().Dict("Pages"))
			if n != res.Pages || n != d.PageCount() || n < c.min {
				t.Fatalf("leaves %d, result %d, reader %d, want at least %d", n, res.Pages, d.PageCount(), c.min)
			}
			if dir := os.Getenv("ONERENDER_PDF_DUMP"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, "render-"+c.name+".pdf"), b, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
