package onerender

import "testing"

func TestPreservedLineBreakTakesNoRoomInRightToLeftLine(t *testing.T) {
	// The line break that ends a right-to-left line sits at the visual left of
	// its run; it must not push the run's other glyphs onto the next run.
	p := newTestPage(t, `<style>body{margin:0}div{font:20px/1 "Liberation Mono";width:300px;white-space:pre-wrap;direction:rtl}</style><div id=a>nine ten.
un</div>`, 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var runs []Rect
	for _, it := range l.All() {
		if it.Kind == ItemGlyphRun {
			runs = append(runs, it.Root)
		}
	}
	if len(runs) < 2 {
		t.Fatalf("%d glyph runs", len(runs))
	}
	if a, b := runs[0], runs[1]; a.X+a.W > b.X+1e-6 {
		t.Errorf("the period run %v overlaps the word run %v", a, b)
	}
}

func TestIdeographicSpacesHangAtLineEnd(t *testing.T) {
	// CSS Text 3 section 4.1.3: ideographic spaces at the end of a line hang,
	// so a shrink-to-fit box is as wide as the text before them.
	p := newTestPage(t, `<style>body{margin:0}div{position:absolute;width:max-content;font:16px "Liberation Sans"}</style><div id=a>&#x3042;&#x3042;&#x3000;&#x3000; &#x3000;</div><div id=b>&#x3042;&#x3042;</div>`, 800, 600)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); a.W != b.W {
		t.Errorf("width with hanging ideographic spaces is %v, want %v", a.W, b.W)
	}
}

func TestLeadingPreservedSpaceDoesNotShiftLeftLine(t *testing.T) {
	// Only the spaces at the end of a line hang out of it; the space that
	// starts a left-to-right line is part of it and pushes the text right.
	p := newTestPage(t, `<style>body{margin:0}div{font:20px monospace;width:60px;white-space:pre-wrap;word-break:break-word}</style><div> <span id=s>XX</span> XXX </div>`, 800, 600)
	if s := rectOf(t, p, "s"); !near(s.X, 12) {
		t.Errorf("text after the leading space starts at %v, want 12", s.X)
	}
}
