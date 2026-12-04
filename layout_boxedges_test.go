package onerender

import "testing"

func TestRTLBoxEdgesSitOnTheirPhysicalSide(t *testing.T) {
	// A right-to-left inline box keeps its start edge (margin, border,
	// padding) on the right even when the text inside is Latin and runs left to
	// right, and a left-to-right box in a right-to-left paragraph keeps it on
	// the left (observed in browsers).
	p := newTestPage(t, `<body style="margin:0;font:16px 'Liberation Sans'"><p id=p style="direction:rtl;width:400px;margin:0">ab <span id=s style="padding:0 20px 0 0;margin:0 4px;border:2px solid">cd</span> ef</p>
<p id=q style="width:400px;margin:0">ab <span id=t style="direction:rtl;padding:0 20px 0 0;margin:0 4px;border:2px solid">cd</span> ef</p>`, 800, 300)
	for _, id := range []string{"s", "t"} {
		b := rectOf(t, p, id)
		txt := p.TextRects(p.Tree().FirstChild(byID(t, p, id)))
		if len(txt) != 1 {
			t.Fatalf("%s: text rects %v", id, txt)
		}
		// Left padding is 0 and the border 2: the text starts 2px in.
		if got := txt[0].X - b.X; got < 1.99 || got > 2.01 {
			t.Errorf("%s: text starts %v from the box's left edge, want 2 (box %v)", id, got, b)
		}
	}
}
