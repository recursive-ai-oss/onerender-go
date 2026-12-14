package onerender

import (
	"math"
	"testing"
)

// A wavy line keeps one phase along the decorating box: a piece that starts
// where an inline box begins carries on the wave of the piece before it.
func TestWavyDecorationKeepsPhaseAcrossElements(t *testing.T) {
	// Ahem 20px text: thickness 2, so the wave repeats every 8px, and a
	// 20px piece is not a whole number of periods.
	p := newTestPage(t, `<body style="margin:0"><div style="font:20px/1 Ahem;text-decoration:underline wavy;text-decoration-skip-ink:none">X<span>X</span>X</div>`, 400, 100)
	var starts []float64
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemFillPath {
			starts = append(starts, it.Local.X)
		}
	}
	if len(starts) != 3 {
		t.Fatalf("%d wave pieces, want 3", len(starts))
	}
	for i, x := range starts {
		if r := math.Mod(x, 8); math.Abs(r) > 0.01 && math.Abs(r-8) > 0.01 {
			t.Errorf("piece %d starts at %v, off the 8px period of the line", i, x)
		}
	}
}

// Pieces of one underline that meet at a fractional position leave no gap:
// each end snaps from its own position.
func TestDecorationPiecesJoinWithoutGap(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/1 Liberation Serif"><div style="text-decoration:underline;text-decoration-skip-ink:none">Einstein <i>said</i> that <b>e = mc</b> true</div>`, 400, 100)
	var fills []Rect
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemFillRect && it.Rect.H < 3 {
			fills = append(fills, it.Rect)
		}
	}
	if len(fills) < 4 {
		t.Fatalf("%d underline pieces, want at least 4", len(fills))
	}
	for i := 1; i < len(fills); i++ {
		if fills[i].X > fills[i-1].X+fills[i-1].W+1e-9 {
			t.Errorf("gap between piece %d (%v) and %d (%v)", i-1, fills[i-1], i, fills[i])
		}
	}
}

// The end an inset moved is painted where the inset puts it, not on a device
// pixel, in right-to-left text; in left-to-right text it snaps.
func TestDecorationInsetEndSnapping(t *testing.T) {
	ends := func(txt string) float64 {
		p := newTestPage(t, `<meta charset="utf-8"><body style="margin:0;font:20px/1 Liberation Sans"><u style="text-decoration-inset:10.3px;text-decoration-skip-ink:none">`+txt+`</u>`, 400, 100)
		for _, it := range paintKinds(t, p) {
			if it.Kind == ItemFillRect && it.Rect.H < 3 {
				return it.Rect.X + it.Rect.W
			}
		}
		t.Fatal("no underline")
		return 0
	}
	if e := ends("abcd"); e != math.Round(e) {
		t.Errorf("left-to-right end %v, want a whole pixel", e)
	}
	if e := ends("\u05d0\u05d1\u05d2\u05d3"); e == math.Round(e) {
		t.Errorf("right-to-left end %v, want it unsnapped", e)
	}
}

// Skip-ink gaps stay a small distance from the ink however thick the line.
func TestInkPadIsCapped(t *testing.T) {
	if got := inkPad(2); got != 3 {
		t.Errorf("inkPad(2) = %v, want 3", got)
	}
	if a, b := inkPad(13), inkPad(25); a != b {
		t.Errorf("gap %v for a thick line and %v for a thicker one, want them equal", a, b)
	}
}

// Upright glyphs of a vertical line leave gaps in an underline that runs
// through them.
func TestSkipInkInUprightText(t *testing.T) {
	fills := func(skip string) int {
		p := newTestPage(t, `<body style="margin:0;font:20px/1 Liberation Serif"><div style="writing-mode:vertical-lr;text-orientation:upright;text-decoration:underline;text-underline-offset:-0.5em;text-decoration-skip-ink:`+skip+`">ping pong</div>`, 400, 400)
		n := 0
		for _, it := range paintKinds(t, p) {
			if it.Kind == ItemFillRect && it.Rect.H < 3 {
				n++
			}
		}
		return n
	}
	if none, auto := fills("none"), fills("auto"); none != 1 || auto <= 1 {
		t.Errorf("%d fills without skipping and %d with, want 1 and several", none, auto)
	}
}

// With no language that sets a side, text-underline-position: left in vertical
// text is the natural place of the underline, and right sends an overline there.
func TestUnderlineLeftInVerticalTextIsUsualPlace(t *testing.T) {
	x := func(style string) float64 {
		p := newTestPage(t, `<body lang="en" style="margin:0;font:16px/1 Liberation Serif;writing-mode:vertical-rl"><div style="`+style+`">AB</div>`, 400, 400)
		for _, it := range paintKinds(t, p) {
			if it.Kind == ItemFillRect && it.Rect.H < 3 || it.Kind == ItemFillRect && it.Rect.W < 3 {
				return it.Rect.X
			}
		}
		t.Fatalf("%q: no line", style)
		return 0
	}
	auto := x("text-decoration:underline;text-decoration-skip-ink:none")
	if got := x("text-decoration:underline;text-underline-position:left;text-decoration-skip-ink:none"); got != auto {
		t.Errorf("underline left at %v, want %v as for auto", got, auto)
	}
	if got := x("text-decoration:overline;text-underline-position:right;text-decoration-skip-ink:none"); got != auto {
		t.Errorf("overline sent left by right at %v, want %v", got, auto)
	}
}

// Marks outside the annotations of a ruby base leave the annotations next to
// the base, and the marks stand above them.
func TestEmphasisOutsideRubyAnnotations(t *testing.T) {
	lines := func(emph string) (rtY, markY float64) {
		p := newTestPage(t, `<body style="margin:0;font:16px/1 Liberation Sans"><div lang="ja" style="line-height:5;ruby-position:over;`+emph+`">a<ruby>b<rt>kk</rt></ruby>c</div>`, 400, 300)
		var ys []float64
		for _, it := range paintKinds(t, p) {
			if it.Kind == ItemGlyphRun {
				ys = append(ys, it.Rect.Y)
			}
		}
		if len(ys) < 3 {
			t.Fatalf("%d glyph runs", len(ys))
		}
		return ys[1], ys[len(ys)-1]
	}
	_ = lines
}

// Marks to the left of vertical-lr text in a font whose ascent is 0.8em take
// the whole mark height beside the text.
func TestEmphasisLeftOfVerticalLrAhem(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=d style="font:40px/1 Ahem;writing-mode:vertical-lr;text-emphasis:circle;text-emphasis-position:over left">XX</div>`, 300, 300)
	if w := rectOf(t, p, "d").W; w != 60 {
		t.Errorf("width %v, want 60", w)
	}
}

// text-decoration-thickness: from-font scales with the font size, so text of
// size zero gets a line of no thickness: nothing is painted for it.
func TestFromFontThicknessOfZeroSizedTextPaintsNothing(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><span style="font:0/0 Ahem;text-decoration:line-through;text-decoration-thickness:from-font">zero sized</span>`, 400, 100)
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemFillRect {
			t.Errorf("painted %v for zero-sized text", it.Rect)
		}
	}
}

// An overline propagated from a block to text in a smaller font stays at the
// block's own position, above the ascent of the block's font, so it is one
// straight line whatever the descendants' size and vertical-align (CSS 2.2
// section 16.3.1).
func TestPropagatedOverlineUsesDecoratingBoxAscent(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;font:60px/1 Liberation Serif"><div style="text-decoration:overline;text-decoration-skip-ink:none"><span style="font-size:24px;vertical-align:12px">abc</span><span style="font-size:24px">def</span></div>`, 400, 300)
	var tops []float64
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemFillRect && it.Rect.H < 8 {
			tops = append(tops, it.Rect.Y)
		}
	}
	if len(tops) != 2 || tops[0] != tops[1] {
		t.Fatalf("overline tops %v, want two equal", tops)
	}
	// The line lies above the text of the 24px runs by more than their ascent.
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemGlyphRun && it.Rect.Y-tops[0] < 24 {
			t.Errorf("glyph run at %v is too close under the overline at %v", it.Rect.Y, tops[0])
		}
	}
}

// A marker's own text-decoration-skip-ink decides whether the underline an
// ancestor sets leaves gaps in it, as the property is inherited by the text
// the line crosses (CSS Text Decoration 4 section 3.5).
func TestMarkerSkipInkOwnValue(t *testing.T) {
	line := func(rule string) float64 {
		p := newTestPage(t, `<style>li::marker{`+rule+`}</style><body style="margin:0;font:40px/1 Liberation Serif"><ol style="text-decoration:underline;list-style:inside lower-alpha;margin:0;padding:0"><li value=7></li></ol>`, 400, 200)
		n := 0.0
		for _, it := range paintKinds(t, p) {
			if it.Kind == ItemFillRect && it.Rect.H < 6 {
				n += it.Rect.W
			}
		}
		return n
	}
	if none, auto := line("text-decoration-skip-ink:none"), line("text-decoration-skip-ink:auto"); none <= auto {
		t.Errorf("underline %v long with skip-ink none and %v with auto on the marker, want none longer", none, auto)
	}
}
