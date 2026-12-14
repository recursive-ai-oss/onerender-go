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

// The baseline of a horizontal line in the document sits on a whole device
// pixel whatever fraction layout left the line at.
func TestLineBaselineIsWholePixel(t *testing.T) {
	origin := func(margin string) float64 {
		src := `<style>body{margin:0}p{margin:` + margin + ` 0 0;font:16px/1 Liberation Sans}</style><p>Hello</p>`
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
	a, b := origin("10.3px"), origin("10.4px")
	if a != b || a != float64(int(a)) {
		t.Errorf("baselines %v and %v: want one whole pixel", a, b)
	}
}

// The baseline of a vertical line sits on a whole device pixel across the
// line.
func TestVerticalLineBaselineIsWholePixel(t *testing.T) {
	x := func(left string) float64 {
		src := `<style>body{margin:0}p{margin:0;position:absolute;left:` + left + `;top:0;writing-mode:vertical-rl;font:16px/1 Liberation Sans}</style><p>Hello</p>`
		p := newTestPage(t, src, 200, 100)
		var l DisplayList
		if err := p.Paint(&l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for i, it := range l.All() {
			if it.Kind == ItemPushTransform && it.Matrix[0] == 0 {
				_ = i
				return it.Matrix[4]
			}
		}
		t.Fatal("no turned frame")
		return 0
	}
	a, b := x("10.3px"), x("10.4px")
	if a != b || a != float64(int(a)) {
		t.Errorf("turned frames at %v and %v: want one whole pixel", a, b)
	}
}

// A line of the tiling font that also uses a fallback face keeps the baseline
// layout gave it, so its glyph squares stay on the pixel rows of the boxes
// beside them.
func TestTilingFontWithFallbackKeepsBaseline(t *testing.T) {
	src := `<style>body{margin:0}p{margin:10px 0 0;font:16px/1 Ahem}</style><p>X&#8192;X</p>`
	p := newTestPage(t, src, 200, 100)
	var l DisplayList
	if err := p.Paint(&l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for i, it := range l.All() {
		if it.Kind == ItemGlyphRun {
			found = true
			if y := l.RunOf(i).Origin[1]; y < 22.79 || y > 22.81 {
				t.Errorf("baseline %v, want 22.8 (top 10 plus the 12.8 px ascent)", y)
			}
		}
	}
	if !found {
		t.Fatal("no glyph run")
	}
}
