package onerender

import "testing"

// Boxes of a preserve-3d context that lie in one plane stack as they do in
// an ordinary stacking context: a positioned descendant of the parent that
// comes after a child context in tree order paints above that child, even
// though the child is a plane of its own.
func TestPreserve3DCoplanarKeepsStackingOrder(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><style>
div{position:absolute;top:0;left:0;width:100px;height:100px;background:red}
.outer{position:relative;transform-style:preserve-3d}
.sib{transform-style:preserve-3d}
.child{background:green}
</style><div class=outer id=o><div class=sib id=s></div><div id=f><div class=child id=c></div></div></div>`)
	s := itemsOf(p, l, "s", ItemFillRect)
	f := itemsOf(p, l, "f", ItemFillRect)
	c := itemsOf(p, l, "c", ItemFillRect)
	if len(s) != 1 || len(f) != 1 || len(c) != 1 {
		t.Fatalf("fills: sibling %d, flattener %d, child %d", len(s), len(f), len(c))
	}
	if !(s[0] < f[0] && f[0] < c[0]) {
		t.Errorf("paint order sibling %d, flattener %d, child %d: want ascending", s[0], f[0], c[0])
	}
}

// A negative z-index child context still paints above the parent's own
// background and below its in-flow content.
func TestPreserve3DNegativeChildBetweenBackgroundAndContent(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=o style="width:100px;height:100px;background:blue;transform-style:preserve-3d;position:relative"><div id=n style="position:absolute;z-index:-1;width:50px;height:50px;background:red;transform-style:preserve-3d"></div><div id=in style="height:20px;background:green"></div></div>`)
	o := itemsOf(p, l, "o", ItemFillRect)
	n := itemsOf(p, l, "n", ItemFillRect)
	in := itemsOf(p, l, "in", ItemFillRect)
	if len(o) != 1 || len(n) != 1 || len(in) != 1 {
		t.Fatalf("fills: %d %d %d", len(o), len(n), len(in))
	}
	if !(o[0] < n[0] && n[0] < in[0]) {
		t.Errorf("order %d %d %d, want background, negative child, content", o[0], n[0], in[0])
	}
}
