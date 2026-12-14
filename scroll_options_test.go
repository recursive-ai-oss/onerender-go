package onerender

import "testing"

const scrollOptsDoc = `<body style="margin:0"><style>#c{width:300px;height:200px;overflow:auto}#big{width:1200px;height:1000px;position:relative}
.t{position:absolute;width:100px;height:50px}</style>
<div id=c><div id=big><div class=t id=a style="left:500px;top:400px"></div><div class=t id=b style="left:20px;top:20px"></div></div></div>
<div style="height:3000px"></div>`

func TestScrollIntoViewWithAlignment(t *testing.T) {
	cases := []struct {
		name string
		o    ScrollIntoViewOptions
		x, y float64
	}{
		{"default", ScrollIntoViewOptions{}, 300, 400},
		{"start", ScrollIntoViewOptions{Block: ScrollAlignStart, Inline: ScrollAlignStart}, 500, 400},
		{"center", ScrollIntoViewOptions{Block: ScrollAlignCenter, Inline: ScrollAlignCenter}, 400, 325},
		{"end", ScrollIntoViewOptions{Block: ScrollAlignEnd, Inline: ScrollAlignEnd}, 300, 250},
		{"nearest", ScrollIntoViewOptions{Block: ScrollAlignNearest, Inline: ScrollAlignNearest}, 300, 250},
		{"center block only", ScrollIntoViewOptions{Block: ScrollAlignCenter}, 300, 325},
	}
	for _, c := range cases {
		p := newTestPage(t, scrollOptsDoc, 800, 600)
		sc := byID(t, p, "c")
		p.ScrollIntoViewWith(byID(t, p, "a"), c.o)
		if x, y := p.ScrollOffset(sc); x != c.x || y != c.y {
			t.Errorf("%s: scroll %v,%v, want %v,%v", c.name, x, y, c.x, c.y)
		}
	}
	// An element in view with nearest does not move the container.
	p := newTestPage(t, scrollOptsDoc, 800, 600)
	p.ScrollIntoViewWith(byID(t, p, "b"), ScrollIntoViewOptions{Block: ScrollAlignNearest, Inline: ScrollAlignNearest})
	if x, y := p.ScrollOffset(byID(t, p, "c")); x != 0 || y != 0 {
		t.Errorf("visible element moved the container to %v,%v", x, y)
	}
}

func TestScrollIntoViewContainer(t *testing.T) {
	const doc = `<body style="margin:0"><div id=o style="margin-top:1000px;width:300px;height:200px;overflow:auto">
<div id=i style="margin:300px 0 0 100px;width:200px;height:100px;overflow:auto"><div style="width:600px;height:900px"><div id=tg style="margin:400px 0 0 300px;width:60px;height:30px"></div></div></div>
<div style="height:1500px"></div></div><div style="height:2000px"></div>`
	p := newTestPage(t, doc, 800, 600)
	p.ScrollIntoViewWith(byID(t, p, "tg"), ScrollIntoViewOptions{Container: ScrollContainerNearest})
	if _, y := p.ScrollOffset(p.tree.root); y != 0 {
		t.Errorf("nearest container scrolled the viewport to %v", y)
	}
	if _, y := p.ScrollOffset(byID(t, p, "i")); y != 400 {
		t.Errorf("inner scroller at %v, want 400", y)
	}
	q := newTestPage(t, doc, 800, 600)
	q.ScrollIntoViewWith(byID(t, q, "tg"), ScrollIntoViewOptions{})
	if _, y := q.ScrollOffset(q.tree.root); y != 1000 {
		t.Errorf("all containers: viewport at %v, want 1000", y)
	}
}

func TestSmoothScrollFollowsTheClock(t *testing.T) {
	p := newTestPage(t, scrollOptsDoc, 800, 600)
	sc := byID(t, p, "c")
	if !p.ScrollToWith(sc, 0, 300, ScrollOptions{Behavior: ScrollBehaviorSmooth}) {
		t.Fatal("smooth scroll reported nothing to do")
	}
	if _, y := p.ScrollOffset(sc); y != 0 || !p.ScrollAnimating() {
		t.Fatalf("scroll moved before the clock did: y=%v animating=%v", y, p.ScrollAnimating())
	}
	p.Advance(50)
	_, mid := p.ScrollOffset(sc)
	if mid <= 0 || mid >= 300 {
		t.Fatalf("scroll %v after 50 ms, want between 0 and 300", mid)
	}
	p.Advance(2000)
	if _, y := p.ScrollOffset(sc); y != 300 || p.ScrollAnimating() {
		t.Fatalf("scroll %v animating=%v at the end, want 300 and done", y, p.ScrollAnimating())
	}
	// Instant wins over scroll-behavior: smooth, and auto follows it.
	q := newTestPage(t, `<body style="margin:0"><style>#c{scroll-behavior:smooth;width:300px;height:200px;overflow:auto}#big{width:1200px;height:1000px}</style><div id=c><div id=big></div></div>`, 800, 600)
	c := byID(t, q, "c")
	q.ScrollToWith(c, 0, 100, ScrollOptions{Behavior: ScrollBehaviorInstant})
	if _, y := q.ScrollOffset(c); y != 100 {
		t.Errorf("instant scroll at %v", y)
	}
	q.ScrollToWith(c, 0, 200, ScrollOptions{})
	if _, y := q.ScrollOffset(c); y != 100 || !q.ScrollAnimating() {
		t.Errorf("auto with scroll-behavior: smooth jumped to %v", y)
	}
	q.CancelScrollAnimations()
	if q.ScrollAnimating() {
		t.Error("cancel left an animation")
	}
}
