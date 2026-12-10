package onerender

import "testing"

// A text area whose height asks for its content is as tall as its lines, with
// the horizontal scrollbar inside that height, so the lines overflow and a
// vertical scrollbar shows, as in a text area of that many rows.
func TestTextareaContentKeywordHeight(t *testing.T) {
	const text = "sample text 1 sample text 1\nsample text 2 sample text 2\nsample text 3 sample text 3\nsample text 4 sample text 4\nsample text 5 sample text 5\nsample text 6 sample text 6\nsample text 7 sample text 7"
	p := NewPage(Options{Width: 400, Height: 800, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<style>textarea{font:20px monospace;margin:0;white-space:pre}</style>
<textarea id=k rows=3 cols=12 style="height:max-content">`+text+`</textarea>
<textarea id=r rows=7 cols=12>`+text+`</textarea>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if k, r := rectOf(t, p, "k"), rectOf(t, p, "r"); k.H != r.H || k.W != r.W {
		t.Errorf("max-content text area %vx%v, want %vx%v as with rows=7", k.W, k.H, r.W, r.H)
	}
}
