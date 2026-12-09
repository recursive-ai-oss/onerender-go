package onerender

import (
	"fmt"
	"math"
	"testing"
)

// underlineSpans returns the x extents of the underline fills on a page.
func underlineSpans(t *testing.T, html string) [][2]float64 {
	t.Helper()
	p := newTestPage(t, html, 600, 200)
	var out [][2]float64
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemFillRect && it.Rect.H < 5 && it.Rect.W > 1 {
			span := [2]float64{it.Rect.X, it.Rect.X + it.Rect.W}
			if len(out) == 0 || out[len(out)-1] != span {
				out = append(out, span)
			}
		}
	}
	return out
}

// text-decoration-inset moves the ends of a decorating box's line: positive
// values trim, negative ones extend, and a two-value form sets the start and
// end separately (CSS Text Decoration 4 section 2.9.1).
func TestDecorationInsetMovesEnds(t *testing.T) {
	const sty = `<style>body{margin:0;font:20px/1 "Liberation Serif"}u{text-decoration-skip-ink:none;%s}</style><div><u>brown</u></div>`
	page := func(inset string) [2]float64 {
		got := underlineSpans(t, fmt.Sprintf(sty, inset))
		if len(got) != 1 {
			t.Fatalf("%q: %d underline fills, want 1", inset, len(got))
		}
		return got[0]
	}
	base := page("")
	for _, c := range []struct {
		inset    string
		dLo, dHi float64
	}{
		{"text-decoration-inset:5px", 5, -5},
		{"text-decoration-inset:-4px", -4, 4},
		{"text-decoration-inset:10px -10px", 10, 10},
		{"text-decoration-inset:0 50%", 0, -(base[1] - base[0]) / 2},
	} {
		got := page(c.inset)
		if math.Abs(got[0]-base[0]-c.dLo) > 1 || math.Abs(got[1]-base[1]-c.dHi) > 1 {
			t.Errorf("%s: underline %v, want %v to %v", c.inset, got, base[0]+c.dLo, base[1]+c.dHi)
		}
	}
	if got := underlineSpans(t, fmt.Sprintf(sty, "text-decoration-inset:3em")); len(got) != 0 {
		t.Errorf("an inset longer than the text leaves %v, want no underline", got)
	}
}

// The inset applies only to the outer ends of a box that wraps: the lines
// break across the box without being trimmed there.
func TestDecorationInsetSkipsLineBreak(t *testing.T) {
	const sty = `<style>body{margin:0;font:20px/1 "Liberation Serif"}u{text-decoration-skip-ink:none;%s}div{width:70px}</style><div>aa <u>bbb ccc</u></div>`
	base := underlineSpans(t, fmt.Sprintf(sty, ""))
	inset := underlineSpans(t, fmt.Sprintf(sty, "text-decoration-inset:-6px"))
	if len(base) != len(inset) || len(base) < 2 {
		t.Fatalf("fills %v and %v, want the same number, at least two", base, inset)
	}
	if inset[0][0] != base[0][0]-6 {
		t.Errorf("start of the first piece %v, want %v", inset[0][0], base[0][0]-6)
	}
	if inset[0][1] != base[0][1] {
		t.Errorf("end of the first line %v, want it unchanged at %v", inset[0][1], base[0][1])
	}
	last := len(base) - 1
	if inset[last][1] != base[last][1]+6 || inset[last][0] != base[last][0] {
		t.Errorf("last piece %v, want it extended only at its end from %v", inset[last], base[last])
	}
}

// Percentages in text-decoration-thickness and text-underline-offset, also
// inside calc(), are of the font size (CSS Text Decoration 4 sections 2.3
// and 3.3).
func TestDecorationLengthPercentages(t *testing.T) {
	const sty = `<style>body{margin:0;font:20px/1 "Liberation Serif"}u{text-decoration-skip-ink:none;%s}</style><div><u>brown</u></div>`
	fill := func(css string) Rect {
		p := newTestPage(t, fmt.Sprintf(sty, css), 600, 200)
		for _, it := range paintKinds(t, p) {
			if it.Kind == ItemFillRect && it.Rect.H < 12 && it.Rect.W > 1 {
				return it.Rect
			}
		}
		t.Fatalf("%s: no underline", css)
		return Rect{}
	}
	if a, b := fill("text-decoration-thickness:50%"), fill("text-decoration-thickness:10px"); a.H != b.H {
		t.Errorf("thickness 50%% is %v high, want the %v of 10px", a.H, b.H)
	}
	if a, b := fill("text-underline-offset:calc(50% + 1px)"), fill("text-underline-offset:11px"); a.Y != b.Y {
		t.Errorf("offset calc(50%% + 1px) at %v, want %v of 11px", a.Y, b.Y)
	}
}

// The underline of a decorating box has one thickness and position along the
// whole line, whatever sizes the text inside it has (CSS Text Decoration 3
// section 2.2).
func TestDecorationUniformAcrossFontSizes(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:40px/1 "Liberation Serif"}u{text-decoration-skip-ink:none}small{font-size:10px}</style><div><u>aa<small>bb</small>cc</u></div>`, 600, 200)
	var hs, ys []float64
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemFillRect && it.Rect.H < 12 && it.Rect.W > 1 {
			hs, ys = append(hs, it.Rect.H), append(ys, it.Rect.Y)
		}
	}
	if len(hs) < 3 {
		t.Fatalf("%d underline pieces, want 3", len(hs))
	}
	for i := range hs {
		if hs[i] != hs[0] || ys[i] != ys[0] {
			t.Fatalf("pieces %v high at %v: want one thickness and position", hs, ys)
		}
	}
}

// A calc() mixing a percentage and a length is a valid inset: the percentage
// is of the decorating box's extent along the line.
func TestDecorationInsetCalcWithPercentage(t *testing.T) {
	const sty = `<style>body{margin:0;font:20px/1 "Liberation Serif"}u{text-decoration-skip-ink:none;%s}</style><div><u>brown</u></div>`
	base := underlineSpans(t, fmt.Sprintf(sty, ""))
	got := underlineSpans(t, fmt.Sprintf(sty, "text-decoration-inset:calc(10% + 4px) calc(-10% - 6px)"))
	if len(base) != 1 || len(got) != 1 {
		t.Fatalf("fills %v and %v, want one each", base, got)
	}
	w := base[0][1] - base[0][0]
	lo, hi := base[0][0]+w/10+4, base[0][1]+w/10+6
	if math.Abs(got[0][0]-lo) > 1 || math.Abs(got[0][1]-hi) > 1 {
		t.Errorf("underline %v, want %v to %v", got[0], lo, hi)
	}
}

// A block's decoration runs over the content of its line: the padding of an
// inline box inside it does not move where the inset is measured from.
func TestDecorationInsetBlockIgnoresInlinePadding(t *testing.T) {
	const sty = `<style>body{margin:0;font:20px/1 "Liberation Serif"}div{text-decoration:underline;text-decoration-skip-ink:none;text-decoration-inset:-8px}%s</style><div><b>brown</b></div>`
	base := underlineSpans(t, fmt.Sprintf(sty, ""))
	pad := underlineSpans(t, fmt.Sprintf(sty, "b{padding:0 30px}"))
	if len(base) != 1 || len(pad) != 1 {
		t.Fatalf("fills %v and %v, want one each", base, pad)
	}
	if got, want := pad[0][0], base[0][0]+30; math.Abs(got-want) > 1 {
		t.Errorf("underline starts at %v, want %v (8px before the text, which moved 30px)", got, want)
	}
}

// An inline box's own padding is outside the content the inset is measured
// from.
func TestDecorationInsetInlineIgnoresOwnPadding(t *testing.T) {
	const sty = `<style>body{margin:0;font:20px/1 "Liberation Serif"}u{text-decoration-skip-ink:none;text-decoration-inset:6px;%s}</style><div><u>brown</u></div>`
	base := underlineSpans(t, fmt.Sprintf(sty, ""))
	pad := underlineSpans(t, fmt.Sprintf(sty, "padding:0 25px"))
	if len(base) != 1 || len(pad) != 1 {
		t.Fatalf("fills %v and %v, want one each", base, pad)
	}
	if got, want := pad[0], [2]float64{base[0][0] + 25, base[0][1] + 25}; math.Abs(got[0]-want[0]) > 1 || math.Abs(got[1]-want[1]) > 1 {
		t.Errorf("underline %v, want %v: 6px in from the text at each end", got, want)
	}
}

// A decoration length in ch is measured with the element's own font: here a
// 40px monospace face, whose zero is 24px wide, not the cascade's estimate.
func TestDecorationInsetChUsesFont(t *testing.T) {
	const sty = `<style>body{margin:0;font:40px "Liberation Mono"}u{text-decoration-skip-ink:none;%s}</style><div><u>brown</u></div>`
	base := underlineSpans(t, fmt.Sprintf(sty, ""))
	got := underlineSpans(t, fmt.Sprintf(sty, "text-decoration-inset:-0.5ch"))
	if len(base) != 1 || len(got) != 1 {
		t.Fatalf("fills %v and %v, want one each", base, got)
	}
	if math.Abs(got[0][0]-(base[0][0]-12)) > 1 || math.Abs(got[0][1]-(base[0][1]+12)) > 1 {
		t.Errorf("underline %v, want %v: 12px (half a ch) past the text at each end", got[0], [2]float64{base[0][0] - 12, base[0][1] + 12})
	}
}
