package onerender

import "testing"

func TestStaticPositionFollowsSelfAlignmentInBlock(t *testing.T) {
	// CSS Position 3 section 4.1: a box without insets in a block container
	// is aligned in the container's content box by its own self-alignment.
	p := newTestPage(t, `<style>body{margin:0}#c{position:relative;width:100px;height:100px}
#b{width:75px;height:50px;border:5px solid}
#a{position:absolute;width:20px;height:10px;justify-self:end;align-self:end}</style>
<div id=c><div id=b><div id=a></div></div></div>`, 800, 600)
	r := rectOf(t, p, "a")
	if !near(r.X, 60) || !near(r.Y, -5) {
		t.Errorf("a at %v,%v, want 60,-5", r.X, r.Y)
	}
}

func TestStaticPositionAlignedInPercentSizedBlock(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}.container{border:1px solid;position:relative;width:100px;height:100px;display:inline-block;margin-left:50px}
.block{display:block;width:75%;height:50%;border:5px dotted blue}
#a{width:50px;height:50px;position:absolute;left:auto;right:auto;top:auto;bottom:auto;justify-self:end;align-self:end}</style>
<div class=container><div class=block>
  <div id=a></div>
</div></div>`, 800, 600)
	r := rectOf(t, p, "a")
	if !near(r.X, 50+1+5+75-50) || !near(r.Y, 1+5-50) {
		t.Errorf("a at %v,%v", r.X, r.Y)
	}
}

func TestStaticPositionBlockAxisHasNoExtent(t *testing.T) {
	// CSS Position 3 section 4.1: in the block axis of a block container the
	// static-position rectangle is empty, so an end-aligned box ends where its
	// flow position is.
	p := newTestPage(t, `<style>body{margin:0}#c{position:relative;width:100px;height:100px}
#a{position:absolute;width:20px;height:10px;align-self:end}</style>
<div id=c><div style="height:30px"></div><div id=a></div></div>`, 800, 600)
	if r := rectOf(t, p, "a"); !near(r.Y, 20) {
		t.Errorf("y = %v, want 20", r.Y)
	}
}

func TestAbsoluteBoxWithBothInsetsAlignsInTheirSpace(t *testing.T) {
	// CSS Box Alignment 3 section 6.1.1: with both insets set, align-self
	// and justify-self place the box in the space they leave, and a value
	// other than normal gives an auto size its content size.
	p := newTestPage(t, `<style>body{margin:0}#c{position:relative;width:100px;height:100px}
#a{position:absolute;inset:0;justify-self:end;align-self:center}
#a:before{content:'';display:block;width:20px;height:10px}</style>
<div id=c><div id=a></div></div>`, 800, 600)
	r := rectOf(t, p, "a")
	if !near(r.X, 80) || !near(r.Y, 45) || !near(r.W, 20) || !near(r.H, 10) {
		t.Errorf("a = %v, want 80,45 20x10", r)
	}
}

func TestStaticPositionAlignsInVerticalBlock(t *testing.T) {
	// In a vertical writing mode the inline axis runs down, so end-aligned
	// boxes end at the bottom of the content box and at the block-flow
	// position across.
	p := newTestPage(t, `<style>body{margin:0}#c{position:relative;width:100px;height:100px;writing-mode:vertical-rl}
#b{width:75px;height:50px;border:5px solid}
#a{position:absolute;width:20px;height:10px;justify-self:end;align-self:end}</style>
<div id=c><div id=b>
<div id=a></div>
</div></div>`, 800, 600)
	r, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	t.Logf("a %v b %v", r, b)
	if !near(r.Y, b.Y+5+50-10) {
		t.Errorf("y = %v, want %v", r.Y, b.Y+45)
	}
}

func TestStaticPositionAlignsInVerticalLRBlock(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}.container{border:1px solid;position:relative;width:100px;height:100px;display:inline-block;margin-left:50px;writing-mode:vertical-lr}
.block{display:block;width:75%;height:50%;border:5px dotted blue}
#a{position:absolute;width:50px;height:50px;left:auto;right:auto;top:auto;bottom:auto;justify-self:end;align-self:end}</style>
<div class=container><div class=block>
  <div id=a></div>
</div></div>`, 800, 600)
	r := rectOf(t, p, "a")
	t.Logf("a %v", r)
	// The content box starts at x=50+1+5 and ends at y=1+5+50.
	if !near(r.X, 50+1+5-50) || !near(r.Y, 1+5+50-50) {
		t.Errorf("a at %v,%v", r.X, r.Y)
	}
}

func TestInlineBlockWithOnlyAbsoluteContentSitsOnItsMarginEdge(t *testing.T) {
	// CSS 2.2 section 10.8.1: an inline-block with no in-flow line boxes has
	// its bottom margin edge as baseline, whatever the writing mode inside.
	for _, wm := range []string{"horizontal-tb", "vertical-lr", "vertical-rl"} {
		p := newTestPage(t, `<style>body{margin:0}.c{position:relative;width:100px;height:100px;display:inline-block;margin-bottom:50px;writing-mode:`+wm+`}
.c>div{position:absolute;width:10px;height:10px}</style>
<div class=c id=f><div></div></div><br><div class=c id=n><div></div></div>`, 800, 600)
		r := rectOf(t, p, "n")
		t.Logf("%s: second row at %v, first at %v", wm, r.Y, rectOf(t, p, "f").Y)
		if wm != "horizontal-tb" {
			ph := newTestPage(t, `<style>body{margin:0}.c{position:relative;width:100px;height:100px;display:inline-block;margin-bottom:50px}
.c>div{position:absolute;width:10px;height:10px}</style>
<div class=c id=f><div></div></div><br><div class=c id=n><div></div></div>`, 800, 600)
			if h := rectOf(t, ph, "n"); !near(r.Y, h.Y) {
				t.Errorf("%s: second row at %v, horizontal gives %v", wm, r.Y, h.Y)
			}
		}
	}
}

func TestJustifySelfPlacesBlockLevelBoxInBlockContainer(t *testing.T) {
	// CSS Box Alignment 3 section 6.1: justify-self applies to block-level
	// boxes, and a value other than normal gives an auto width its fit-content
	// size.
	p := newTestPage(t, `<style>body{margin:0}#c{width:300px}#c>div{height:10px}</style>
<div id=c><div id=e style="width:100px;justify-self:end"></div>
<div id=m style="width:100px;justify-self:center"></div>
<div id=a style="justify-self:center"><div style="width:60px;height:10px"></div></div>
<div id=n style="width:100px"></div></div>`, 800, 600)
	for _, w := range []struct {
		id   string
		x, w float64
	}{{"e", 200, 100}, {"m", 100, 100}, {"a", 120, 60}, {"n", 0, 100}} {
		if r := rectOf(t, p, w.id); !near(r.X, w.x) || !near(r.W, w.w) {
			t.Errorf("%s at x=%v w=%v, want x=%v w=%v", w.id, r.X, r.W, w.x, w.w)
		}
	}
}

func TestAlignContentOnBlockContainsFloats(t *testing.T) {
	// CSS Box Alignment 3 section 5.1: a block container with a non-normal
	// align-content is a formatting context root, so it contains its floats.
	p := newTestPage(t, `<style>body{margin:0}#c{align-content:start}</style>
<div id=c><div style="float:left;height:30px;width:10px"></div></div>`, 800, 600)
	if r := rectOf(t, p, "c"); !near(r.H, 30) {
		t.Errorf("height %v, want 30", r.H)
	}
}
