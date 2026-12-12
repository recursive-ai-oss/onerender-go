package onerender_test

import (
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// The edges of an inline box are put on whole device pixels for hit testing,
// so a point a sliver before the next box's fractional left edge belongs to
// the next box.
func TestInlineBoxesHitTestOnSnappedEdges(t *testing.T) {
	doc, err := onehtml.ParseBytes([]byte(`<body style="margin:0;line-height:20px"><span id=a style="padding-left:20.4px"></span><span id=b style="padding-left:30px"></span>`))
	if err != nil {
		t.Fatal(err)
	}
	page := onerender.NewPage(onerender.Options{Width: 200, Height: 100})
	if err := page.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	page.Layout()
	id := func(x float64) string {
		v, _ := page.Tree().Attr(page.ElementFromPoint(x, 5), "id")
		return v
	}
	if got := id(20.2); got != "b" {
		t.Errorf("point at 20.2 hits %q, want b (a's right edge snaps to 20)", got)
	}
	if got := id(19.8); got != "a" {
		t.Errorf("point at 19.8 hits %q, want a", got)
	}
}
