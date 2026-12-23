package raster

import (
	"testing"

	"recursiveai.org/go/onerender"
)

type countingPixels struct{ calls int }

func (s *countingPixels) ImagePixels(onerender.ImageHandle) (int, int, []byte, bool) {
	s.calls++
	return 5, 5, make([]byte, 100), true
}

// A render holds a bounded amount of texture, and images that do not fit in
// it together are asked for again only so often.
func TestRenderHoldsBoundedImageMemory(t *testing.T) {
	s := &countingPixels{}
	r := &renderer{opt: &Options{Images: s}, maxHeld: 250}
	for i := range 3000 {
		r.texture(onerender.ImageHandle(1 + i%3))
		if r.held > 250 {
			t.Fatalf("%d bytes held, limit 250", r.held)
		}
	}
	// Three first fetches, then at most twice the limit fetched again.
	if s.calls > 3+5 {
		t.Errorf("asked %d times for three images", s.calls)
	}
	if r.texture(1) == nil && r.texture(2) == nil && r.texture(3) == nil {
		t.Error("nothing is held")
	}
}
