package onerender

import "testing"

// The canvas background stays out of the viewport's stable scrollbar gutters
// and, when the root element has no height, is positioned against the
// scrollport; a fixed root is placed inside the gutters, not past them.
func TestCanvasBackgroundBetweenViewportGutters(t *testing.T) {
	const css = `html{scrollbar-gutter:stable both-edges;background-image:linear-gradient(to right,green,blue)}`
	for name, extra := range map[string]string{"empty root": "", "fixed root": ";position:fixed;inset:0"} {
		p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
		if err := p.LoadDocument(parseHTML(t, `<!DOCTYPE html><style>`+css+`html{margin:0`+extra+`}</style>`)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		var fills []Rect
		for _, it := range paintKinds(t, p) {
			if it.Kind == ItemFillRect {
				fills = append(fills, it.Rect)
			}
		}
		if len(fills) != 1 || fills[0] != (Rect{15, 0, 770, 600}) {
			t.Errorf("%s: fills %v, want one 770x600 fill at x=15", name, fills)
		}
	}
}

// A scrollbar that shows may be transparent, so the canvas background still
// reaches under it.
func TestCanvasBackgroundReachesUnderShownScrollbar(t *testing.T) {
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<!DOCTYPE html><style>html{overflow:scroll;background:black}</style>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemFillRect && it.Rect.X == 0 && it.Rect.X+it.Rect.W == 800 {
			return
		}
	}
	t.Error("no canvas fill spans the whole viewport width")
}
