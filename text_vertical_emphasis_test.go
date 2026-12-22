package onerender

import (
	"math"
	"testing"
)

// Marks of a vertical line stand upright whatever their shape (CSS Text
// Decoration 4 section 3.2): a triangle is a glyph taller than it is wide,
// not one turned with the line.
func TestVerticalEmphasisMarksStandUpright(t *testing.T) {
	for _, mode := range []string{"vertical-rl", "vertical-lr"} {
		p := cjkPage(t, `<div style="font:20px/1 Liberation Sans;writing-mode:`+mode+`;text-emphasis:filled triangle">ab</div>`)
		n := 0
		for _, r := range hangRuns(t, p) {
			if r.text == "\u25b2" {
				n++
				if !(r.box.H > r.box.W) {
					t.Errorf("%s: mark box %v is turned with the line", mode, r.box)
				}
			}
		}
		if n != 2 {
			t.Errorf("%s: %d marks, want 2", mode, n)
		}
	}
}

// With no half-leading to spare, marks of a vertical line hang from the
// font's content area, and what the ascent holds above 0.8em moves the marks
// on the right outward (observed in browsers): Liberation Sans at 20px, whose
// ascent is 2px above 0.8em, puts them 2px further out than Ahem would.
func TestVerticalEmphasisMarkSides(t *testing.T) {
	gap := func(mode, pos string) float64 {
		p := cjkPage(t, `<div id=d style="font:20px/1 Liberation Sans;writing-mode:`+mode+`;text-emphasis:filled circle;text-emphasis-position:`+pos+`">xy</div>`)
		var text, mark hangRun
		for _, r := range hangRuns(t, p) {
			switch r.text {
			case "xy":
				text = r
			case "\u25cf":
				mark = r
			}
		}
		if text.text == "" || mark.text == "" {
			t.Fatalf("%s %s: no runs", mode, pos)
		}
		return math.Abs((mark.box.X + mark.box.W/2) - (text.box.X + text.box.W/2))
	}
	for _, mode := range []string{"vertical-rl", "vertical-lr"} {
		if right, left := gap(mode, "over right"), gap(mode, "over left"); right != 16.5 || left != 14.5 {
			t.Errorf("%s: marks on the right are %.2f from the text and on the left %.2f, want 16.5 and 14.5", mode, right, left)
		}
	}
}

// A mark whose glyph comes from a fallback face is centred by that face's own
// ascent and descent, as the upright text of that face is.
func TestVerticalEmphasisMarkFallbackFace(t *testing.T) {
	centre := func(mark string) float64 {
		p := cjkPage(t, `<div style="font:20px/1 Liberation Sans;writing-mode:vertical-rl;text-emphasis:'`+mark+`'">x</div>`)
		for _, r := range hangRuns(t, p) {
			if r.text == mark {
				return r.box.X + r.box.W/2
			}
		}
		t.Fatalf("no mark %q", mark)
		return 0
	}
	// Liberation Sans has the asterisk; the ideograph is from the CJK face.
	if own, other := centre("*"), centre("\u6f22"); other-own != 1 {
		t.Errorf("mark centres %.2f and %.2f, want 1 apart", own, other)
	}
}

// The shape keywords' marks stay upright unless the text beside them is set
// sideways.
func TestEmphasisUprightByOrientation(t *testing.T) {
	for _, c := range []struct {
		mark string
		o    TextOrientation
		up   bool
	}{
		{"\u2022", TextOrientationMixed, true}, {"\u25b2", TextOrientationUpright, true},
		{"\u2022", TextOrientationSideways, false}, {"*", TextOrientationSideways, true},
	} {
		if got := emphasisUpright(c.mark, c.o); got != c.up {
			t.Errorf("emphasisUpright(%q, %v) = %v", c.mark, c.o, got)
		}
	}
}
