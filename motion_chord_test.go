package onerender

import (
	"math"
	"testing"
)

// On a curve cut into chords, the direction between chord midpoints follows
// the curve's tangent rather than the chord's own.
func TestMotionPointSmoothsChordDirection(t *testing.T) {
	const n, r = 128, 100.0
	pts := make([]shapePt, n)
	for i := range pts {
		a := 2 * math.Pi * float64(i) / n
		pts[i] = shapePt{r * math.Cos(a), r * math.Sin(a)}
	}
	subs := []mpSub{{pts: pts, closed: true}}
	total := polyLength(subs)
	worst := 0.0
	for k := 0; k < 200; k++ {
		d := total * (float64(k) + 0.37) / 200
		p, dir := motionPoint(subs, d, true)
		// The tangent of a circle at p is the radius turned a quarter.
		want := shapePt{-p.y, p.x}.norm()
		worst = math.Max(worst, math.Acos(math.Min(1, dir.dot(want)))*180/math.Pi)
	}
	// A chord of this circle is 4.9 units long, so its own direction is up to
	// 1.4 degrees off the tangent at its ends.
	if worst > 0.3 {
		t.Errorf("direction off the tangent by %.2f degrees, want under 0.3", worst)
	}
}
