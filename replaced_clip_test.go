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
