package onerender

import (
	"errors"
	"testing"
)

func TestIntersectionClipsAndMargins(t *testing.T) {
	const doc = `<body style="margin:0"><style>.t{position:absolute;background:#ccc}</style>
<div id=r style="position:absolute;left:50px;top:50px;width:300px;height:200px;overflow:auto"><div style="position:relative;width:1000px;height:1000px">
<div class=t id=a style="left:250px;top:150px;width:100px;height:100px"></div><div class=t id=far style="left:600px;top:600px;width:100px;height:100px"></div></div></div>
<div id=h style="position:absolute;left:500px;top:50px;width:100px;height:100px;overflow:hidden"><div class=t id=in style="left:60px;top:60px;width:100px;height:100px"></div></div>
<div class=t id=edge style="left:0;top:600px;width:50px;height:0"></div>
<div style="height:3000px"></div>`
	p := newTestPage(t, doc, 1280, 600)
	th := []float64{0, 0.25, 0.5, 0.75, 1}
	r := byID(t, p, "r")
	got, err := p.Intersection(byID(t, p, "a"), IntersectionOptions{Root: r, Thresholds: th})
	if err != nil {
		t.Fatal(err)
	}
	if !got.IsIntersecting || got.Ratio != 0.25 || got.ThresholdIndex != 2 ||
		got.IntersectionRect != (Rect{300, 200, 50, 50}) || got.RootBounds != (Rect{50, 50, 300, 200}) {
		t.Errorf("clipped by the root: %+v", got)
	}
	got, _ = p.Intersection(byID(t, p, "a"), IntersectionOptions{Root: r, RootMargin: "20px", Thresholds: th})
	if got.Ratio != 0.49 || got.RootBounds != (Rect{30, 30, 340, 240}) {
		t.Errorf("rootMargin 20px: %+v", got)
	}
	got, _ = p.Intersection(byID(t, p, "a"), IntersectionOptions{Root: r, RootMargin: "10%"})
	if got.RootBounds != (Rect{20, 30, 360, 240}) {
		t.Errorf("rootMargin 10%%: %+v", got.RootBounds)
	}
	got, _ = p.Intersection(byID(t, p, "far"), IntersectionOptions{Root: r, Thresholds: th})
	if got.IsIntersecting || got.Ratio != 0 || got.ThresholdIndex != 1 || got.IntersectionRect != (Rect{}) {
		t.Errorf("target outside the root: %+v", got)
	}
	// An ancestor that clips cuts the box even though the root is the viewport.
	got, _ = p.Intersection(byID(t, p, "in"), IntersectionOptions{})
	if got.Ratio != 0.16 || got.IntersectionRect != (Rect{560, 110, 40, 40}) {
		t.Errorf("clipped by an ancestor: %+v", got)
	}
	// A zero-sized target on the viewport edge touches it.
	got, _ = p.Intersection(byID(t, p, "edge"), IntersectionOptions{})
	if !got.IsIntersecting || got.Ratio != 1 {
		t.Errorf("edge target: %+v", got)
	}
	// A root that is not an ancestor reports nothing.
	got, _ = p.Intersection(byID(t, p, "in"), IntersectionOptions{Root: r})
	if got.IsIntersecting {
		t.Errorf("unrelated root intersects: %+v", got)
	}
	if _, err := p.Intersection(byID(t, p, "a"), IntersectionOptions{RootMargin: "5em"}); !errors.Is(err, ErrRootMargin) {
		t.Errorf("rootMargin 5em: %v", err)
	}
	if _, err := p.Intersection(byID(t, p, "a"), IntersectionOptions{Thresholds: []float64{2}}); !errors.Is(err, ErrThreshold) {
		t.Errorf("threshold 2: %v", err)
	}
}
