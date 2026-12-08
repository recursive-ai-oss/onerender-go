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
