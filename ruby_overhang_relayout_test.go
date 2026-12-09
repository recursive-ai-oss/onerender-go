package onerender

import "testing"

// A ruby that overhangs the spaces beside it keeps the same geometry when the
// page is laid out again, as it is when a scrollbar narrows the viewport: the
// overhang is not applied a second time to the kept fragment.
func TestRubyOverhangStableAcrossRelayout(t *testing.T) {
	const page = `<meta charset=utf-8><body style="margin:0" lang=ja><style>ruby{ruby-overhang:spaces;ruby-align:center}div.t{font:20px/1 Ahem;width:max-content}rt{font-size:10px}</style>` +
		`<div class=t>あ<span id=p>）</span><ruby id=r><span id=b>あ</span><rt id=t>ああああああああ</rt></ruby>（あ</div>`
	layout := func(src string) *Page {
		p := NewPage(Options{Width: 400, Height: 200, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
		if err := p.LoadDocument(parseHTML(t, src)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		return p
	}
	short := layout(page)
	tall := layout(page + `<div style="height:3000px"></div>`)
	for _, id := range []string{"p", "r", "b", "t"} {
		a, b := rectOf(t, short, id), rectOf(t, tall, id)
		if !near(a.X, b.X) || !near(a.W, b.W) {
			t.Errorf("%s: x=%v w=%v in the short page, x=%v w=%v in the tall one", id, a.X, a.W, b.X, b.W)
		}
	}
}
