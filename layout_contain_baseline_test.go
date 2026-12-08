package onerender

import "testing"

// A list box with layout containment has no baseline to give, so it sits on
// its bottom margin edge like any box without one (CSS Containment 2
// section 3.2); the same list box without containment sits a little above it.
func TestContainedListBoxSitsOnItsBottomEdge(t *testing.T) {
	for _, tc := range []struct {
		contain string
		bottom  bool
	}{{"contain:layout", true}, {"", false}} {
		p := newTestPage(t, `<style>body{margin:0;font:20px Liberation Sans}</style><div><span id=s>x</span><select id=l multiple style="height:40px;`+tc.contain+`"><option>a</option></select></div>`, 400, 200)
		l, s := rectOf(t, p, "l"), rectOf(t, p, "s")
		// The text's baseline is the line's baseline; a box on its bottom edge
		// puts that edge on it.
		baseline := s.Y + 18
		got := baseline - (l.Y + l.H)
		if tc.bottom && (got < -0.5 || got > 0.5) || !tc.bottom && got > -2 {
			t.Errorf("%q: bottom edge %v from the baseline, want on it = %v", tc.contain, got, tc.bottom)
		}
	}
}

// A drop-down select with layout containment sits on the line like a button
// with the same box: both have no baseline of their own.
func TestContainedSelectAlignsWithButton(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}button,select{appearance:none;contain:layout;width:20px;height:20px;border:2px solid;margin:5px;padding:2px}</style><button id=b></button><select id=s></select>`, 400, 100)
	b, s := rectOf(t, p, "b"), rectOf(t, p, "s")
	if b.Y != s.Y || b.H != s.H {
		t.Errorf("button at y=%v h=%v, select at y=%v h=%v: want the same", b.Y, b.H, s.Y, s.H)
	}
}
