package onerender

import "testing"

// The content of a replaced box is trimmed to the curve of its content edge,
// in whatever display the box has (CSS Backgrounds 3 section 5.3).
func TestReplacedContentClipsToRoundedEdge(t *testing.T) {
	for _, d := range []string{"block", "table", "inline-block"} {
		p := newTestPage(t, `<body style="margin:0"><img style="width:25px;height:50px;object-fit:none;border-radius:2px;display:`+d+`" src="`+svgWidthOnly+`">`, 200, 100)
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		clip, image := -1, -1
		for i, it := range l.Items() {
			switch it.Kind {
			case ItemPushClipRRect:
				clip = i
			case ItemImage:
				image = i
			}
		}
		if image < 0 || clip < 0 || clip > image {
			t.Errorf("display %s: clip at %d, image at %d, want the image inside a rounded clip", d, clip, image)
		}
	}
}

// An inside marker in a vertical line is an ordinary inline box there: the
// item is as wide as one holding the same text in an inline box of the
// marker's size.
func TestVerticalInsideMarkerSizesItsLine(t *testing.T) {
	a := newTestPage(t, `<style>html{writing-mode:vertical-rl}ol{list-style-position:inside;padding:0;margin:0}.s{font-size:20px}.s::marker{font-size:40px}</style><ol><li id=a class=s>1.</li></ol>`, 400, 400)
	b := newTestPage(t, `<style>html{writing-mode:vertical-rl}ol{padding:0;margin:0}li{list-style-type:none;font-size:20px}m{font-size:40px;white-space:pre}</style><ol><li id=a><m>1. </m>1.</li></ol>`, 400, 400)
	ra, _ := a.BoundingClientRect(byID(t, a, "a"))
	rb, _ := b.BoundingClientRect(byID(t, b, "a"))
	if ra.W != rb.W {
		t.Errorf("item is %v wide, want %v", ra.W, rb.W)
	}
}

const svgOnePx = `data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='1' height='1'%3E%3Crect width='1' height='1' fill='blue'/%3E%3C/svg%3E`

// An outside image marker beside a zero-size marker font adds nothing to the
// first line of an item in a sideways writing mode: the item is as wide as
// its one line.
func TestSidewaysItemWithImageMarkerKeepsLineSize(t *testing.T) {
	for _, wm := range []string{"sideways-lr", "sideways-rl", "vertical-rl", "vertical-lr"} {
		p := newTestPage(t, `<style>html{writing-mode:`+wm+`}body{margin:0;font:20px/1 "Liberation Sans";height:200px}ul{margin:0;padding:0;list-style:none outside url("`+svgOnePx+`")}::marker{font-size:0}</style><ul><li id=a>AAAAAAA</li></ul>`, 400, 400)
		r, _ := p.BoundingClientRect(byID(t, p, "a"))
		if r.W != 20 {
			t.Errorf("%s: item is %v wide, want 20", wm, r.W)
		}
	}
}

const svg21x10 = `data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='21' height='10'%3E%3Crect width='21' height='10' fill='blue'/%3E%3C/svg%3E`

// An image shown as an iframe's document keeps its natural size, centred on
// whole device pixels, instead of being stretched to the frame.
func TestImageDocumentKeepsNaturalSize(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><iframe style="border:0;width:100px;height:60px" src="`+svg21x10+`"></iframe>`, 200, 100)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range l.Items() {
		if it.Kind == ItemImage {
			found = true
			if it.Rect.W != 21 || it.Rect.H != 10 || it.Rect.X != 40 || it.Rect.Y != 25 {
				t.Errorf("image drawn at %v, want 21x10 at 40,25", it.Rect)
			}
		}
	}
	if !found {
		t.Fatal("no image item")
	}
}

// An item whose only content is an empty inline box has no line to take a
// baseline from, so its symbol marker sits where it does in an empty item.
func TestMarkerOfItemWithEmptySpanMatchesEmptyItem(t *testing.T) {
	markerY := func(html string) float64 {
		p := newTestPage(t, `<style>::marker{font:15px/1 "Liberation Sans"}</style><ul>`+html+`</ul>`, 200, 100)
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for _, it := range l.Items() {
			if it.Kind == ItemFillRoundedRect {
				return it.Rect.Y
			}
		}
		t.Fatal("no marker item")
		return 0
	}
	if a, b := markerY(`<li></li>`), markerY(`<li><span></span></li>`); a != b {
		t.Errorf("marker at %v with an empty span, %v without", b, a)
	}
}
