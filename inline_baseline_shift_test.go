package onerender

import (
	"fmt"
	"testing"
)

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

// A margin and padding on the same inline side that add up to zero still
// keep the line box from being a phantom line box, so the margin of a block
// after it does not collapse through (CSS 2.2 section 8.3.1).
func TestZeroSumInlineEdgeKeepsLine(t *testing.T) {
	const page = `<!DOCTYPE html><body style="margin:0"><div style="float:left;width:50px"><div id=d style="line-height:0"><span style="%s"></span><div style="display:flow-root;margin-top:200px"></div></div></div></body>`
	for _, c := range []struct {
		style string
		h     float64
	}{
		{"padding-left:1px;margin-left:-1px", 200},
		{"padding-right:1px;margin-right:-1px", 200},
		{"padding-top:1px;margin-top:-1px", 0},
	} {
		p := newTestPage(t, sprintfPage(page, c.style), 400, 400)
		if r := rectOf(t, p, "d"); !near(r.H, c.h) {
			t.Errorf("%s: height %v, want %v", c.style, r.H, c.h)
		}
	}
}

func sprintfPage(format string, a ...any) string { return fmt.Sprintf(format, a...) }
