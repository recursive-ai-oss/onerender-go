package onerender

import "testing"

// The lines of a decoration that a block container sets are drawn along the
// baseline of its line, whatever vertical-align the inline boxes inside have
// (CSS 2.2 section 16.3.1): all the underlines join into one.
func TestDecorationIgnoresDescendantVerticalAlign(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}div{font:40px/1 "Liberation Serif";text-decoration:underline;text-decoration-skip-ink:none}
span{font-size:16px}#up{vertical-align:12px}#down{vertical-align:-12px}</style>
<div><span><span id=up>aaaa</span><span>bbbb</span><span id=down>cccc</span></span></div>`, 400, 200)
	var ys []float64
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemFillRect && it.Rect.H < 5 && it.Rect.W > 10 {
			ys = append(ys, it.Rect.Y)
		}
	}
	if len(ys) == 0 {
		t.Fatal("no underline fills")
	}
	for _, y := range ys {
		if y != ys[0] {
			t.Fatalf("underlines at %v: want one line", ys)
		}
	}
}

// An inline box that sets the decoration itself carries it along when it is
// raised: the line belongs to that box.
func TestDecorationFollowsOwnVerticalAlign(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:20px/1 "Liberation Serif"}span{text-decoration:underline;text-decoration-skip-ink:none}</style>
<p style="margin:0"><span>aaaa</span><span style="vertical-align:10px">bbbb</span></p>`, 400, 200)
	var ys []float64
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemFillRect && it.Rect.H < 5 && it.Rect.W > 10 {
			ys = append(ys, it.Rect.Y)
		}
	}
	lo, hi := ys[0], ys[0]
	for _, y := range ys {
		lo, hi = min(lo, y), max(hi, y)
	}
	if hi-lo < 9 {
		t.Fatalf("underlines at %v: the raised box's line should lie 10px higher", ys)
	}
}
