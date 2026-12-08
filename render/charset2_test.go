package render_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/onepdf"
	pdftext "recursiveai.org/go/onepdf/text"

	"recursiveai.org/go/onerender/render"
)

// A line whose characters come from different fonts is several glyph runs over
// one text; the extracted text holds the line once, not once per run.
func TestPDFMixedFontLineExtractsOnce(t *testing.T) {
	b, _, err := render.PDFBytes("<p>caf\u00e9 \u2713 caf\u00e9</p>", "", render.Options{}, render.PDFOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := onepdf.OpenBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	pg, _ := d.Page(0)
	tx, err := pdftext.Page(pg)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(tx.Text()); got != "caf\u00e9 \u2713 caf\u00e9" {
		t.Errorf("extracted %q", got)
	}
}
