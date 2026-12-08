package onerender

import "testing"

func TestAbsSameFlowInVerticalContainerKeepsPhysicalSize(t *testing.T) {
	p := newTestPage(t, `<!doctype html><style>body{margin:0}.c{position:relative;width:80px;height:100px;writing-mode:vertical-rl}.p{border:solid transparent;border-width:10px 15px 20px 25px;writing-mode:horizontal-tb}.s{width:10px;height:20px}.i{position:absolute;width:30px;height:35px;writing-mode:vertical-rl}</style><div class=c><div class=p><div class=s></div><div class=i id=a></div></div></div>`, 800, 600)
	wantRect(t, p, "a", 55, 30, 30, 35)
}

func TestSidewaysChildOfSameFlowReadsTheFrameView(t *testing.T) {
	// sideways-rl runs along the same axes as vertical-rl, so a sideways-rl
	// block in a vertical-rl one is laid out in the same frame: its children's
	// inline-size is still the height.
	p := newTestPage(t, `<!doctype html><style>body{margin:0}.c{writing-mode:vertical-rl;width:45px;height:40px}.p{writing-mode:sideways-rl}.a{inline-size:20px;block-size:15px}</style><div class=c><div class=p><div id=a class=a></div></div></div>`, 800, 600)
	wantRect(t, p, "a", 30, 0, 15, 20)
}

func TestChUnitOfUprightTextIsTheVerticalAdvance(t *testing.T) {
	// Upright digits stack by their vertical advance, so 5ch makes the box as
	// wide as five of them are tall (CSS Values 4 section 6.1.1).
	p := newTestPage(t, `<!doctype html><style>div{font-size:20px;writing-mode:vertical-rl;text-orientation:upright}#a{width:5ch}</style><div id=a>00000</div>`, 800, 600)
	r := rectOf(t, p, "a")
	if !near(r.W, r.H) {
		t.Errorf("box is %v by %v, want a square", r.W, r.H)
	}
}

func TestVerticalCellAlignsContentAlongItsOwnBlockAxis(t *testing.T) {
	// A vertical cell in a horizontal table moves its content across the cell
	// for vertical-align: top is the left side, bottom the right side.
	p := newTestPage(t, `<!doctype html><style>body{margin:0}table{border-spacing:0}td{padding:0;width:100px;height:100px;writing-mode:vertical-lr}i{display:block;width:30px;height:20px}</style><table><tr><td style="vertical-align:top"><i id=a></i></td><td style="vertical-align:middle"><i id=b></i></td><td style="vertical-align:bottom"><i id=c></i></td></tr></table>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 30, 20)
	wantRect(t, p, "b", 135, 0, 30, 20)
	wantRect(t, p, "c", 270, 0, 30, 20)
}

func TestCollapsedBordersOfVerticalTableAreDrawnOnTheirPageEdges(t *testing.T) {
	// The border between two cells in a vertical table lies on a physical
	// edge that is not the one the table's frame calls bottom.
	p := newTestPage(t, `<!doctype html><style>body{margin:0}table{border-collapse:collapse;writing-mode:vertical-lr}td{padding:0;width:10px;height:10px}#a{border-bottom:4px solid green}#b{border-top:4px solid red}</style><table><tr><td id=a></td><td id=b></td></tr></table>`, 800, 600)
	cb := byID(t, p, "a")
	box := p.boxOfNode(cb)
	if box == nil || box.collB == nil {
		t.Fatal("no collapsed borders on the cell")
	}
	if got := box.collB.physical(); got.style[EdgeBottom] != BorderSolid || got.style[EdgeTop] != BorderNone {
		t.Errorf("physical sides = %v, want solid bottom", got.style)
	}
}

func TestUprightTextForcesLeftToRightUsedDirection(t *testing.T) {
	// Writing Modes 4 section 5.1: upright text is strong left to right, so a
	// row flex container runs its items down the page even with direction: rtl.
	p := newTestPage(t, `<!doctype html><style>body{margin:0}.f{display:flex;direction:rtl;writing-mode:vertical-rl;text-orientation:upright;height:100px}i{display:block;width:10px;height:10px}</style><div class=f><i id=a></i><i id=b></i></div>`, 800, 600)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); a.Y >= b.Y {
		t.Errorf("a at y=%v, b at y=%v: want a above b", a.Y, b.Y)
	}
}

func TestOrthogonalRoomIsRaisedByTheScrollersMinHeight(t *testing.T) {
	// Writing Modes 4 section 7.3.1: the room along the block axis of the
	// container is the nearest scroll container's height, which min-height
	// can raise.
	p := newTestPage(t, `<!doctype html><style>body{margin:0}#s{width:300px;height:40px;min-height:100px;overflow:hidden;font:20px/1 monospace}#o{writing-mode:vertical-rl}</style><div id=s><div><div id=o>0 0 0 0 0 0 0 0</div></div></div>`, 800, 600)
	if r := rectOf(t, p, "o"); r.H < 60 {
		t.Errorf("height = %v, want the text to use the 100px the scroller has", r.H)
	}
}
