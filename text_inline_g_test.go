package onerender

import (
	"slices"
	"sort"
	"testing"
)

// A raised initial letter lifts the first line by all the room an annotation
// over it took, so the text sits where it does when that line is pulled up by
// the annotation's height by hand (CSS Inline 3 section 5.1).
func TestInitialLetterRaiseOverRubyLinePosition(t *testing.T) {
	const head = `<style>body{margin:0}.s{border:solid 1px green;font:20px/24px 'Liberation Mono';width:230px}`
	letter := head + `.il::first-letter{initial-letter:3 raise;color:lime}</style><div class="s il">Abc <ruby>xyz<rt>XYZ</rt></ruby><br>def<br>ghi<br>jkl<br>mno<br></div>`
	fake := head + `.f{background:lime;float:left;height:80px;margin-top:2px;width:80px}.q{display:inline-block;margin-top:-16px}</style>` +
		`<div class=s><div class=f></div><br><br><div class=q>bc <ruby>xyz<rt>XYZ</rt></ruby></div>def<br>ghi<br>jkl<br>mno<br></div>`
	a := ilRuns(t, newTestPage(t, letter, 800, 600))
	b := ilRuns(t, newTestPage(t, fake, 800, 600))
	// The first run of the letter page is the letter itself. Runs split
	// differently in the two pages, so the heights they sit at are compared.
	ys := func(rs []Rect) []float64 {
		var out []float64
		for _, r := range rs {
			if len(out) == 0 || out[len(out)-1] != r.Y {
				out = append(out, r.Y)
			}
		}
		sort.Float64s(out)
		return slices.Compact(out)
	}
	ya, yb := ys(a[1:]), ys(b)
	// The line with the ruby is what the letter moves: its annotation and
	// base sit at the same heights as in the page with the hand-made offset.
	if len(ya) < 2 || len(yb) < 2 || !near(ya[0], yb[0]) || !near(ya[1], yb[1]) {
		t.Errorf("lines at %v, want %v", ya, yb)
	}
}

// In quirks mode a line break inside a span inherits the line height without
// stretching the line (Quirks Mode Standard section 3.3).
func TestQuirksBreakInSpanKeepsLineHeight(t *testing.T) {
	p := newTestPage(t, `<html><body style="margin:0"><div style="font:20px/100px 'Liberation Mono'"><div style="display:inline-block"><span style="line-height:20px">X</span><br><span style="line-height:40px">X</span></div></div>`, 400, 400)
	runs := ilRuns(t, p)
	if len(runs) != 2 {
		t.Fatalf("%d runs", len(runs))
	}
	if d := runs[1].Y - runs[0].Y; d > 60 {
		t.Errorf("lines %v apart: the break stretched the line", d)
	}
}

// A generated box with display: ruby-text is an annotation like an rt
// element: half the size of its base (CSS Ruby 1 section 3.1).
func TestGeneratedAnnotationIsHalfSize(t *testing.T) {
	h := `<style>rtc::after{display:ruby-text;content:"after"}</style><ruby><rb>base</rb><rtc><rt>text</rt></rtc></ruby>`
	runs := ilRuns(t, newTestPage(t, h, 800, 600))
	var small, big int
	for _, r := range runs {
		if r.H < 12 {
			small++
		} else {
			big++
		}
	}
	if small != 2 || big != 1 {
		t.Errorf("%d half-size runs and %d full-size, want 2 and 1", small, big)
	}
}
