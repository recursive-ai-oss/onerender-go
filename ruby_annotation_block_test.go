package onerender

import "testing"

// A block inside an annotation is centred over the base like the annotation's
// own text (CSS Ruby 1 section 3.1), instead of starting at the column's edge.
func TestBlockInAnnotationIsCentred(t *testing.T) {
	annotationX := func(html string) float64 {
		p := newTestPage(t, html, 800, 300)
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for _, it := range l.Items() {
			if it.Kind == ItemGlyphRun && it.Rect.Y < 20 {
				return it.Rect.X
			}
		}
		t.Fatal("no annotation text painted")
		return 0
	}
	plain := annotationX(`<body style="font-size:64px;margin:0"><ruby>ab12c<rt>xy</ruby>`)
	block := annotationX(`<body style="font-size:64px;margin:0"><ruby>ab12c<rt><div>xy</div></ruby>`)
	if plain <= 0 || block != plain {
		t.Errorf("annotation starts at %v with a block, %v without", block, plain)
	}
}
