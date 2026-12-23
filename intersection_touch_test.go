package onerender

import "testing"

// A target that ends where the root begins intersects it, whatever the last
// digits of its position are.
func TestIntersectionOfTouchingEdges(t *testing.T) {
	root := Rect{0, 0, 200, 400}
	for _, y := range []float64{-16, -16 - 1e-12, -16 + 1e-12} {
		if r, ok := intersectAxes(Rect{15, y, 16, 16}, root, true, true); !ok || r.H < 0 || r.H > 1e-9 {
			t.Errorf("y %v: %v %v, want an empty intersection that counts", y, r, ok)
		}
	}
	if _, ok := intersectAxes(Rect{15, -16.001, 16, 16}, root, true, true); ok {
		t.Error("a thousandth of a pixel apart counts as touching")
	}
}
