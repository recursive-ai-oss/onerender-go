package onerender

import "testing"

// The horizontal scrollbar of a vertical box sits along the bottom whatever
// the direction, so right-to-left content ends at the bottom of the
// scrollport, not at the bottom of the box.
func TestVerticalRtlScrollbarStaysAtBottom(t *testing.T) {
	p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<!doctype html><style>body{margin:0}
#a{writing-mode:vertical-lr;direction:rtl;overflow-x:scroll;width:200px;height:50px}
#b{width:100%;height:100%}</style><div id=a><div id=b></div></div>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	wantRect(t, p, "b", 0, 0, 200, 35)
}
