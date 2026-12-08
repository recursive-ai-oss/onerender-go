package onerender

import "testing"

// A box of the other writing mode inside a size-contained parent with an
// automatic height is sized against the parent's maximum height, else the
// initial containing block, not against the empty box height.
func TestOrthogonalInAutoContainedParent(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=d style="contain:size;width:60px;min-height:30px;max-height:150px;writing-mode:horizontal-tb"><aside id=a style="writing-mode:vertical-rl;overflow:hidden;font:20px/20px Liberation Sans;word-break:break-all">abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz</aside></div></body>`, 400, 300)
	wantRect(t, p, "d", 0, 0, 60, 30)
	wantRect(t, p, "a", 0, 0, 80, 150)
}

// Margins of an empty box in a vertical-lr container collapse through it and
// stay between the container's borders.
func TestVlrEmptyBoxMarginsInsideBorders(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=w style="writing-mode:vertical-lr;border-left:25px solid green;border-right:25px solid green"><div style="height:100px;margin-right:50px"></div><div style="height:100px;margin-right:50px"></div></div></body>`, 400, 300)
	wantRect(t, p, "w", 0, 0, 100, 100)
}

func TestHtbEmptyBoxMarginsInsideBorders(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=w style="border-top:25px solid green;border-bottom:25px solid green"><div style="width:100px;margin-bottom:50px"></div><div style="width:100px;margin-bottom:50px"></div></div></body>`, 400, 300)
	wantRect(t, p, "w", 0, 0, 400, 100)
}

func TestHtbEmptyBoxMarginsInsideBordersOne(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=w style="border-top:25px solid green;border-bottom:25px solid green"><div style="width:100px;margin-bottom:50px"></div></div><div id=v style="border-top:25px solid green;border-bottom:25px solid green"><div style="width:100px;margin-bottom:50px"></div><div style="height:10px;margin-bottom:50px"></div></div></body>`, 400, 300)
	wantRect(t, p, "w", 0, 0, 400, 100)
	wantRect(t, p, "v", 0, 100, 400, 160)
}

func TestAbsVerticalReplacedPercentChild(t *testing.T) {
	p := newScriptPage(t, `<!DOCTYPE html><body style="margin:0"><div style="position:relative;width:200px;height:100px"><div id=a style="position:absolute;background:green;writing-mode:vertical-rl;width:50%"><canvas id=c style="width:100%" width=1 height=1></canvas></div></div></body>`, 400, 300)
	wantRect(t, p, "a", 0, 0, 100, 100)
	wantRect(t, p, "c", 0, 0, 100, 100)
}

// vertical-align on a cell of the other writing mode puts content at the
// block start for top and the block end for bottom, in both stacking
// directions.
func TestOrthogonalCellVerticalAlign(t *testing.T) {
	for _, c := range []struct {
		mode, va string
		x        float64
	}{{"vertical-rl", "top", 50}, {"vertical-rl", "bottom", 0}, {"vertical-lr", "top", 0}, {"vertical-lr", "bottom", 50}} {
		p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><table style="border-spacing:0;font:50px/1 Liberation Sans"><tr><td style="writing-mode:`+c.mode+`;block-size:100px;padding:0;vertical-align:`+c.va+`"><span id=s>X</span></td></tr></table></body>`, 400, 300)
		if r := rectOf(t, p, "s"); (c.x == 50) != (r.X+r.W/2 > 50) {
			t.Errorf("%s %s: span at %v, want at x %v", c.mode, c.va, r, c.x)
		}
	}
}

// Without a border or padding at its start, a box does not contain the margin
// of an empty child that collapsed through itself, even with a border at its
// end: the margin joins the box's own.
func TestEmptyChildMarginJoinsOwnWithoutTopBorder(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=w style="border-bottom:40px solid green"><div style="margin:10px 0"></div></div></body>`, 400, 300)
	if r := rectOf(t, p, "w"); r.H != 40 {
		t.Errorf("#w = %v, want height 40", r)
	}
}

// Generated content of the root element is set in the principal writing mode
// the body gives, not in the root's own.
func TestRootPseudoTakesPrincipalMode(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><style>html{writing-mode:vertical-lr}body{writing-mode:sideways-lr;margin:0}html::after{content:"abc def ghi";font:20px Liberation Sans}</style><body></body>`, 400, 300)
	var after NodeID = NoNode
	for c := p.tree.FirstChild(p.tree.root); c != NoNode; c = p.tree.NextSibling(c) {
		if p.tree.nodes[c].pseudo == PseudoAfter {
			after = c
		}
	}
	if after == NoNode {
		t.Fatal("no ::after")
	}
	if m := p.tree.nodes[after].style.WritingMode; m != WritingModeSidewaysLr {
		t.Errorf("::after writing mode %v, want sideways-lr", m)
	}
}

// vertical-align: middle in a vertical line centres a small box half an
// x-height above the line's central baseline, toward the line's over side.
func TestVerticalMiddleCentralBaseline(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=d style="writing-mode:vertical-lr;font:100px/3 Ahem;text-orientation:mixed">X<span id=s style="font-size:20px;vertical-align:middle">X</span></div></body>`, 400, 300)
	if r := rectOf(t, p, "s"); !near(r.X+r.W, 200) {
		t.Errorf("span = %v, want its right edge at 200", r)
	}
}

// A text-orientation the sideways root mode overrode applies again when the
// root's generated content is set in the body's vertical mode.
func TestRootPseudoKeepsDeclaredOrientation(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><style>html{writing-mode:sideways-rl}html::after{content:"abc";text-orientation:upright}body{writing-mode:vertical-rl}</style><body></body>`, 400, 300)
	for c := p.tree.FirstChild(p.tree.root); c != NoNode; c = p.tree.NextSibling(c) {
		if p.tree.nodes[c].pseudo == PseudoAfter {
			if st := p.tree.nodes[c].style; st.WritingMode != WritingModeVerticalRl || st.TextOrientation != TextOrientationUpright {
				t.Errorf("::after mode %v orientation %v, want vertical-rl upright", st.WritingMode, st.TextOrientation)
			}
		}
	}
}
