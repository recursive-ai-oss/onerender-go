package onerender

import "testing"

// A font whose glyph boxes tile its em draws its baseline on a whole device
// pixel measured from the rounded ascent, so two lines whose tops differ by a
// fraction of a pixel draw the same rows.
func TestTilingFontBaselineSnaps(t *testing.T) {
	origin := func(margin string) float64 {
		src := `<style>body{margin:0}p{margin:` + margin + ` 0 0;font:16px/1 Ahem}</style><p>FAIL</p>`
		p := newTestPage(t, src, 200, 100)
		var l DisplayList
		if err := p.Paint(&l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for i, it := range l.All() {
			if it.Kind == ItemGlyphRun {
				return l.RunOf(i).Origin[1]
			}
		}
		t.Fatal("no glyph run")
		return 0
	}
	a, b := origin("10.875px"), origin("10.547px")
	if a != b {
		t.Errorf("baselines %v and %v differ: lines within the same pixel row must draw alike", a, b)
	}
}
