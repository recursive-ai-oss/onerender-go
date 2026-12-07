package render_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/onepdf"
	pdftext "recursiveai.org/go/onepdf/text"

	"recursiveai.org/go/onerender/render"
)

// A Go string is UTF-8, so a document with no declared charset must not be
// read as windows-1252 (HTML Standard 13.2.3.1: the encoding is certain).
func TestPDFNonASCIIWithoutCharset(t *testing.T) {
	b, _, err := render.PDFBytes(`<p>é ü 漢字 ✓</p>`, "", render.Options{}, render.PDFOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := onepdf.OpenBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pdftext.Page(pg)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(tx.Text()); !strings.HasPrefix(got, "é ü") || strings.ContainsAny(got, "ÃÂ") {
		t.Errorf("extracted %q", got)
	}
}
