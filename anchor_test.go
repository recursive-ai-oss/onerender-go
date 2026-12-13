package onerender

import "testing"

const anchorPage = `<body style="margin:0;font:16px/1 Ahem"><div style="position:relative;width:400px;height:300px">`

// anchor() in an inset resolves to the named anchor's edge in the containing
// block's coordinates (CSS Anchor Positioning 1 section 3).
func TestAnchorFunctionInsets(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:50px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;left:anchor(right);top:anchor(--a bottom);width:10px;height:10px"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 140, 70, 10, 10)
}

// A percentage in anchor() is a fraction of the anchor's size along the
// axis, and a fallback applies only when no anchor is found.
func TestAnchorFunctionPercentAndFallback(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:50px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;left:anchor(--a 25%);top:anchor(--none top, 7px);width:10px;height:10px"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 110, 7, 10, 10)
}

// anchor-size() sizes a box from its anchor, including inside calc().
func TestAnchorSizeFunction(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:50px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;left:0;top:0;position-anchor:--a;width:anchor-size(width);height:calc(anchor-size(height) * 2)"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 0, 0, 40, 40)
}

// position-area places the box in the grid cell of its anchor, here the cell
// above it centred on its column (section 2.2).
func TestPositionAreaTopCenter(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:100px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;position-area:top center;width:10px;height:10px"></div></div></body>`, 500, 400)
	// Column of the anchor is x 100..140; the row above ends at y=100.
	wantRect(t, p, "t", 115, 90, 10, 10)
}

// All three tracks selected align the box on the anchor in that axis (section 4.1).
func TestPositionAreaBottomSpanAll(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:100px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;position-area:bottom span-all;width:10px;height:10px"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 115, 120, 10, 10)
}

// A box that overflows its containing block tries the next fallback
// (section 5): flip-block moves it from above the anchor to below.
func TestPositionTryFlipBlock(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:10px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;bottom:anchor(top);left:anchor(left);width:10px;height:30px;position-try-fallbacks:flip-block"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 100, 30, 10, 30)
}

// A named @position-try rule supplies the fallback's insets.
func TestPositionTryNamedRule(t *testing.T) {
	p := newTestPage(t, `<style>@position-try --f{top:anchor(bottom);bottom:auto}</style>`+anchorPage+`<div style="position:absolute;left:100px;top:10px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;bottom:anchor(top);left:0;width:10px;height:30px;position-try-fallbacks:--f"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 0, 30, 10, 30)
}

// anchor-center centres the box on the anchor along the axis.
func TestAnchorCenter(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:100px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;left:0;right:0;top:0;bottom:0;justify-self:anchor-center;align-self:anchor-center;width:10px;height:6px"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 115, 107, 10, 6)
}

// The implicit anchor of a ::after box is its originating element, and anchor()
// declared in a rule for the pseudo-element resolves against it (section 2.4).
func TestAnchorImplicitPseudoElement(t *testing.T) {
	p := newTestPage(t, `<style>.a::after{content:"";position:absolute;position-anchor:auto;width:10px;height:10px;left:anchor(right);top:anchor(bottom)}</style>`+anchorPage+`<div class=a id=a style="margin:20px 0 0 30px;width:40px;height:20px"></div></div></body>`, 500, 400)
	r := rectOf(t, p, "a")
	if r.X != 30 || r.Y != 20 {
		t.Fatalf("anchor at %v", r)
	}
	pid := p.Tree().PseudoNode(byID(t, p, "a"), PseudoAfter)
	if pid == NoNode {
		t.Fatal("no ::after node")
	}
	pr, ok := p.BoundingClientRect(pid)
	if !ok || pr.X != 70 || pr.Y != 40 {
		t.Fatalf("::after at %v ok=%v, want (70,40)", pr, ok)
	}
}

// no-overflow hides a box that overflows its inset-modified containing block,
// and anchors-valid one whose default anchor is missing (section 6); a hidden
// box leaves no ink and takes no hits.
func TestPositionVisibilityHidesBox(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:10px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;position-area:bottom;width:10px;height:400px;background:red;position-visibility:no-overflow"></div>
<div id=u style="position:absolute;position-anchor:--none;left:0;top:200px;width:10px;height:10px;background:red;position-visibility:anchors-valid;justify-self:anchor-center"></div></div></body>`, 500, 400)
	for _, pt := range [][2]float64{{120, 100}, {5, 205}} {
		if el := p.ElementFromPoint(pt[0], pt[1]); el == byID(t, p, "t") || el == byID(t, p, "u") {
			t.Fatalf("hidden box hit at %v", pt)
		}
	}
}

// A transformed anchor is as big as the bounding box of its transformed
// border box (section 2.2).
func TestAnchorFollowsTransform(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:100px;top:50px;width:40px;height:20px;anchor-name:--a;transform:scale(2);transform-origin:0 0"></div>
<div id=t style="position:absolute;position-anchor:--a;left:anchor(right);top:anchor(bottom);width:anchor-size(width);height:10px"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 180, 90, 80, 10)
}

// A box in a right-to-left root may overflow the left, scrollable side but is
// held back at the right edge (scroll safety, Box Alignment 3 section 4.4).
func TestPositionAreaScrollSafetyRTLRoot(t *testing.T) {
	p := newTestPage(t, `<html dir=rtl><body style="margin:0"><div style="position:absolute;left:300px;top:100px;width:40px;height:40px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;position-area:left center;width:500px;height:10px"></div></body></html>`, 800, 600)
	wantRect(t, p, "t", -200, 115, 500, 10)
}

// A root wider than the viewport in a right-to-left document sits against the
// right edge and overflows to the left (CSS 2.2 section 10.3.3).
func TestRootWiderThanViewportRTL(t *testing.T) {
	p := newTestPage(t, `<html dir=rtl id=r style="width:1200px"><body style="margin:0"></body></html>`, 800, 600)
	wantRect(t, p, "r", -400, 0, 1200, 600)
}

// A later plain declaration of a longhand wins over an earlier shorthand
// that holds anchor(), as the cascade orders them.
func TestAnchorShorthandOrder(t *testing.T) {
	p := newTestPage(t, `<style>#t{position:absolute;position-anchor:--a;inset:anchor(inside);left:7px;width:10px;height:10px}</style>`+anchorPage+`<div style="position:absolute;left:100px;top:50px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 7, 50, 10, 10)
}

// A @position-try rule that unsets an inset gives the property its initial
// value instead of keeping the base style's anchor() (section 6.4); with
// position-try-order the option with the most height wins.
func TestPositionTryUnsetAndOrder(t *testing.T) {
	p := newTestPage(t, `<style>@position-try --below{top:anchor(bottom);bottom:unset}</style>`+anchorPage+`<div style="position:absolute;left:100px;top:50px;width:40px;height:20px;anchor-name:--a"></div>
<div id=t style="position:absolute;position-anchor:--a;bottom:anchor(top);left:anchor(left);width:10px;height:10px;position-try:most-height --below"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 100, 70, 10, 10)
}

// Inside a vertical writing mode the layout runs in a logical frame, and the
// physical keywords of position-area still name physical sides (CSS Anchor
// Positioning 1 section 3.1): the area above the anchor is above it on the
// page, whichever way blocks stack.
func TestPositionAreaPhysicalInVerticalFrame(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}.c{position:relative;width:100px;height:120px;writing-mode:vertical-rl}
.a{border:solid blue 10px;anchor-name:--foo;inset:0;place-self:center;position:absolute}
.t{border:solid 5px;position:absolute;position-anchor:--foo;place-self:center}</style>
<div class=c><div class=a></div><div class=t id=t style="position-area:top"></div><div class=t id=u style="position-area:left"></div></div>`, 400, 300)
	wantRect(t, p, "t", 45, 20, 10, 10)
	wantRect(t, p, "u", 15, 55, 10, 10)
}

// A box centred on its anchor stays inside the inset-modified containing
// block, which can be smaller or larger than the containing block (CSS Box
// Alignment 3 section 4.4).
func TestAnchorCenterKeepsToInsetModifiedBlock(t *testing.T) {
	p := newTestPage(t, anchorPage+`<div style="position:absolute;left:0;top:0;width:6px;height:6px;margin:16px;anchor-name:--a"></div>
<div id=s style="position:absolute;position-anchor:--a;place-self:anchor-center;width:40px;height:40px;inset:6px"></div>
<div id=l style="position:absolute;position-anchor:--a;place-self:anchor-center;width:40px;height:40px;inset:-10px"></div></div></body>`, 500, 400)
	// Centred on (19,19) the 40px box would start at -1: the small block
	// pushes it to its start edge at 6, the enlarged one lets it stay.
	wantRect(t, p, "s", 6, 6, 40, 40)
	wantRect(t, p, "l", -1, -1, 40, 40)
}

// A child that says height: inherit sees the height the fallback gave its
// parent, because the fallback's declarations apply before inheritance
// (section 5).
func TestPositionTryFallbackSizeInherited(t *testing.T) {
	p := newTestPage(t, `<style>@position-try --f{position-area:right center;height:100px}</style>`+anchorPage+`<div style="position:absolute;left:100px;top:100px;width:0;height:100px;anchor-name:--a"></div>
<div style="position:absolute;position-anchor:--a;position-area:left center;position-try-fallbacks:--f;width:150px"><div id=t style="height:inherit"></div></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 100, 100, 150, 100)
}

// A horizontal box in a vertical containing block still aligns toward its
// anchor inside the position-area (Box Alignment 3 section 4; Anchor
// Positioning 1 section 3.4).
func TestPositionAreaOrthogonalBoxAligns(t *testing.T) {
	page := func(order string) *Page {
		return newTestPage(t, `<style>.c{position:relative;width:100px;height:100px;writing-mode:vertical-rl}.a{position:absolute;anchor-name:--a;width:25px;height:25px;left:50px;top:25px}.t{position:absolute;position-anchor:--a;left:100px;position-try-fallbacks:--n,--n flip-block flip-inline;width:15px;height:15px;position-area:top left;position-try-order:`+order+`;writing-mode:horizontal-tb}@position-try --n{left:unset}</style><body style="margin:0"><div class=c><div class=a></div><div id=t class=t></div></div>`, 500, 400)
	}
	wantRect(t, page("most-inline-size"), "t", 75, 50, 15, 15)
	wantRect(t, page("most-block-size"), "t", 35, 10, 15, 15)
}
