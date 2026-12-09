package onerender

import "testing"

// baseline-shift takes the vertical-align keywords that shift, a length or a
// percentage of the element's own line height, and center (CSS Inline 3
// section 4.4).
func TestBaselineShiftLonghand(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="font:20px/2 sans-serif"><span id=a>X</span><span id=b style="baseline-shift:10px">X</span><span id=c style="baseline-shift:-50%">X</span></div></body>`, 400, 400)
	a, b, c := rectOf(t, p, "a"), rectOf(t, p, "b"), rectOf(t, p, "c")
	if !near(a.Y-b.Y, 10) {
		t.Fatalf("10px shift raised by %v, want 10", a.Y-b.Y)
	}
	if !near(c.Y-a.Y, 20) {
		t.Fatalf("-50%% shift lowered by %v, want 20 (half the 40px line height)", c.Y-a.Y)
	}
}

func TestBaselineShiftCenterAndBottom(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="font:20px/1 sans-serif"><span style="font-size:100px;line-height:1">X</span><span id=c style="baseline-shift:center;line-height:1">X</span><span id=b style="baseline-shift:bottom;line-height:1">X</span></div></body>`, 400, 400)
	c := rectOf(t, p, "c")
	b := rectOf(t, p, "b")
	if b.Y+b.H < 99 {
		t.Fatalf("bottom-shifted box ends at %v, want the line bottom (~100)", b.Y+b.H)
	}
	if mid := c.Y + c.H/2; mid < 45 || mid > 55 {
		t.Fatalf("centred box middle at %v, want ~50", mid)
	}
}
