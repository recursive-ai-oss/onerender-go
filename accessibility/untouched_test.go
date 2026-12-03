package accessibility_test

import (
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/accessibility"
)

// FromPage paints into a list of its own: the page keeps its diagnostics.
func TestFromPageLeavesDiagnostics(t *testing.T) {
	doc, _ := onehtml.ParseBytes([]byte("<p>\u0e01\u0e02 no font has these</p>"))
	page := onerender.NewPage(onerender.Options{Width: 200, Height: 100, Fonts: &onerender.Fonts{}})
	_ = page.LoadDocument(doc)
	page.Layout()
	before := len(page.Diagnostics())
	if _, err := accessibility.FromPage(page, accessibility.Options{}); err != nil {
		t.Fatal(err)
	}
	if after := len(page.Diagnostics()); after != before {
		t.Errorf("diagnostics went from %d to %d", before, after)
	}
}
