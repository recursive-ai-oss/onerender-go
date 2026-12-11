package onerender

import "testing"

// The fields of a date face run left to right from the left edge of the
// editing area, also in a right-to-left control (observed in browsers).
func TestDateFaceFieldsStayLeftToRightInRTLControl(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:16px/20px "Liberation Sans"}input{display:block;margin:10px;font:16px 'Liberation Sans'}</style><input type="date" style="direction:rtl" id=a>`, 400, 200)
	c := p.control(byID(t, p, "a"))
	var xs []float64
	for i, n := range c.parts {
		if r, _ := p.BoundingClientRect(n); i%2 == 0 {
			xs = append(xs, r.X)
		}
	}
	if len(xs) != 3 || xs[0] != 12 || !(xs[0] < xs[1] && xs[1] < xs[2]) {
		t.Fatalf("field x positions %v, want month, day, year left to right from 12", xs)
	}
}
