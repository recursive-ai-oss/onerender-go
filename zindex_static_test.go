package onerender

import "testing"

// z-index orders only positioned boxes and flex or grid items: a transformed
// static box makes a stacking context but stays at level 0, so the later
// sibling paints and hit-tests above it (CSS 2.2 section 9.9.1, Transforms 1).
func TestZIndexIgnoredOnStaticTransformed(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0}div{width:100px;height:100px}
#a{background:red;z-index:2;transform:translateX(0)}
#b{background:green;z-index:1;transform:translateY(-100px)}</style><div id=a></div><div id=b></div>`
	p := newTestPage(t, page, 300, 300)
	if got := p.ElementFromPoint(50, 50); got != byID(t, p, "b") {
		t.Errorf("element at (50,50) is not #b")
	}
}

// scale() takes percentages as well as numbers (CSS Transforms 2 section 14).
func TestScalePercentage(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0}#a{width:100px;height:100px;transform:scale(50%%,75%%);transform-origin:0 0}
#b{width:100px;height:100px;scale:25%%;transform-origin:0 0}</style><div id=a></div><div id=b></div>`
	p := newTestPage(t, sprintfPct(page), 300, 300)
	r := rectOf(t, p, "a")
	if !near(r.W, 50) || !near(r.H, 75) {
		t.Errorf("scale(50%%, 75%%): %v", r)
	}
	r = rectOf(t, p, "b")
	if !near(r.W, 25) || !near(r.H, 25) {
		t.Errorf("scale: 25%%: %v", r)
	}
}

func sprintfPct(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		out = append(out, s[i])
		if s[i] == '%' && i+1 < len(s) && s[i+1] == '%' {
			i++
		}
	}
	return string(out)
}

// A transform taken with inherit carries the parent's absolute lengths, not
// the child's own font-relative ones (CSS Transforms 1 sections 6 and 8).
func TestTransformInheritKeepsParentEm(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0;font-size:25px;transform:translate(1em,1em);transform-origin:2em 2em}
div{font-size:100px;transform:inherit;transform-origin:inherit;width:100px;height:100px}</style><div id=d></div>`
	r := rectOf(t, newTestPage(t, page, 300, 300), "d")
	if !near(r.X, 50) || !near(r.Y, 50) {
		t.Errorf("got (%v, %v), want (50, 50)", r.X, r.Y)
	}
}

// An invalid transform computes to none, so it neither moves the box nor
// makes a stacking context for the positioned child inside it.
func TestInvalidTransformMakesNoStackingContext(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0}
#o{transform:quasit}#c{width:100px;height:100px;background:lime;z-index:1;position:relative}
#r{width:100px;height:100px;background:red;position:relative;bottom:100px}</style>
<div id=o><div id=c></div></div><div id=r></div>`
	p := newTestPage(t, page, 300, 300)
	if got := p.ElementFromPoint(50, 50); got != byID(t, p, "c") {
		t.Errorf("element at (50,50) is not #c")
	}
}

// Perspective applies to the children of the element that sets it, not to a
// positioned descendant that merely has it as its containing block (CSS
// Transforms 2 section 13).
func TestPerspectiveSkipsPositionedGrandchild(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=o style="position:relative;width:100px;height:100px;background:red;perspective:100px">
<div id=m><div id=i style="width:100px;height:100px;transform:translateZ(-100px);position:absolute;top:0;left:0;background:green"></div></div></div>`)
	if n := len(itemsOf(p, l, "i", ItemPushTransform3D)); n != 0 {
		t.Errorf("a positioned grandchild takes %d projections from the perspective", n)
	}
	for _, id := range itemsOf(p, l, "i", ItemPushTransform) {
		if m := l.Item(id).Matrix; !near(m[0], 1) || !near(m[3], 1) {
			t.Errorf("the grandchild is scaled by the perspective: %v", m)
		}
	}
	if n := len(itemsOf(p, l, "i", ItemFillRect)); n != 1 {
		t.Errorf("the grandchild paints %d rectangles, want 1", n)
	}
}

// A scale factor may be a calc() number, in a declaration and in a keyframe.
func TestScaleCalcNumber(t *testing.T) {
	const page = `<!doctype html><style>@keyframes k{to{scale:calc(3)}}
#a{width:50px;height:50px;transform-origin:0 0;animation:k linear 2s -1s paused}
#b{width:50px;height:50px;transform-origin:0 0;scale:calc(1 + 1)}</style><div id=a></div><div id=b></div>`
	p := newTestPage(t, page, 300, 300)
	if r := rectOf(t, p, "a"); !near(r.W, 100) {
		t.Errorf("animated: %v", r)
	}
	if r := rectOf(t, p, "b"); !near(r.W, 100) {
		t.Errorf("static: %v", r)
	}
}

// transform-origin takes a third value, the z offset of the origin: moving it
// is the same as wrapping the transform in translateZ() (CSS Transforms 2
// section 6).
func TestTransformOriginZ(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=a style="position:absolute;top:0;width:100px;height:100px;transform:translatez(-10px) rotatex(45deg) translatez(10px);transform-origin:0 0 0"></div>
<div id=b style="position:absolute;top:0;width:100px;height:100px;transform:rotatex(45deg);transform-origin:0 0 -10px"></div>`)
	a, b := itemsOf(p, l, "a", ItemPushTransform), itemsOf(p, l, "b", ItemPushTransform)
	if len(a) != 1 || len(b) != 1 {
		t.Fatalf("transforms: a %d, b %d", len(a), len(b))
	}
	ma, mb := l.Item(a[0]).Matrix, l.Item(b[0]).Matrix
	for i := range ma {
		if !near(ma[i], mb[i]) {
			t.Fatalf("matrices differ at %d: %v vs %v", i, ma, mb)
		}
	}
}

// A block inside an inline child of a preserve-3d box does not join the 3D
// context: the inline flattens it, so the two quarter turns do not cancel.
func TestInlineParentFlattens3D(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div style="width:100px;height:100px;transform-style:preserve-3d;transform:rotateX(90deg)">
<span><div id=i style="width:100px;height:100px;transform:rotateX(-90deg);background:red"></div></span></div>`)
	ts := itemsOf(p, l, "i", ItemPushTransform)
	if len(ts) != 1 {
		t.Fatalf("%d transforms for the inner block, want 1", len(ts))
	}
	if m := l.Item(ts[0]).Matrix; !near(m[3], 0) {
		t.Errorf("the inner block stands edge-on in its own plane, got %v", m)
	}
}
