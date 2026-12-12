package onerender_test

import (
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// Lengths enter layout as multiples of 1/64 px, cut toward zero: 0.67em of
// 28px is 18.76px, which browsers lay out as 18.75px.
func TestEmMarginsAreCutTo64ths(t *testing.T) {
	doc, err := onehtml.ParseBytes([]byte(`<body style="margin:0;font:28px/32px Arial"><h1 style="font-size:28px;margin:.67em 0;height:32px">x</h1><p id=p style="margin:0;padding-left:.67em">y`))
	if err != nil {
		t.Fatal(err)
	}
	page := onerender.NewPage(onerender.Options{Width: 300, Height: 200})
	if err := page.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	page.Layout()
	r, _ := page.BoundingClientRect(page.NodeOf(doc.ElementByID("p")))
	if r.Y != 18.75+32+18.75 {
		t.Errorf("p top = %v, want %v", r.Y, 18.75+32+18.75)
	}
}
