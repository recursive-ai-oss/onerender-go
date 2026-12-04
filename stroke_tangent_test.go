package onerender

import (
	"math"
	"testing"
)

// A stroke joins a curve to its neighbour by the curve's exact end tangent,
// not by the first chord of the flattened curve (SVG stroke linejoin).
func TestStrokeJoinUsesExactTangent(t *testing.T) {
	var pb PathBuilder
	pb.MoveTo(0, 0)
	pb.QuadTo(50, 0, 100, 50) // leaves the origin exactly along +x
	pb.LineTo(0, 50)          // and the close arrives going -y
	pb.Close()
	got := strokePath(pb.P, 10)
	minX, minY := math.Inf(1), math.Inf(1)
	for i := 0; i+1 < len(got.Coords); i += 2 {
		minX = math.Min(minX, got.Coords[i])
		minY = math.Min(minY, got.Coords[i+1])
	}
	// A right-angle miter at the origin reaches (-5, -5).
	if math.Abs(minX+5) > 1e-6 || math.Abs(minY+5) > 1e-6 {
		t.Fatalf("miter tip at (%v, %v), want (-5, -5)", minX, minY)
	}
}
