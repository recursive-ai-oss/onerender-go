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
