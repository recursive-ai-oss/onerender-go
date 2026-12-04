package onerender

import "testing"

// Buttons and text fields pad their block axis by one pixel and their inline
// axis by their larger amount, in every writing mode (observed in browsers).
func TestVerticalControlPaddingIsLogical(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="writing-mode:vertical-rl;height:300px"><button id=b style="font:13.3333px Liberation Sans">Go</button> <input id=i value=abc style="font:13.3333px Liberation Sans"></div></body>`, 400, 300)
	if r := rectOf(t, p, "b"); !near(r.W, 21) || r.H < 33 || r.H > 34.5 {
		t.Errorf("button = %v, want 21 wide and about 33.8 tall", r)
	}
	if r := rectOf(t, p, "i"); !near(r.W, 21) {
		t.Errorf("text field = %v, want 21 wide", r)
	}
}

// In a vertical line the central baseline is the dominant one: a box with no
// baseline of its own is centred on it, which makes the lines of a slider and
// a progress bar 24 and 24.7 px thick, not 26.8 (observed in browsers).
func TestVerticalControlsCentred(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/1.25 Liberation Sans"><div id=d style="writing-mode:vertical-rl;height:300px"><input type=range id=r style="margin:4px"><progress id=g style="margin:4px"></progress></div></body>`, 400, 300)
	if r := rectOf(t, p, "g"); r.X < 3.5 || r.X > 4.5 {
		t.Errorf("progress = %v, want it 4 px from the left edge", r)
	}
	if r := rectOf(t, p, "d"); r.W > 49.2 {
		t.Errorf("block = %v, want at most 49 wide", r)
	}
}

// Upright characters of a face with no vertical metrics advance by the font's
// height, spaces included, and a neighbouring box with another orientation
// does not decide it.
func TestUprightLatinAdvance(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="writing-mode:vertical-rl;font:20px Liberation Sans"><span id=m>Mixed</span> <span id=u style="text-orientation:upright">Up 12</span></div></body>`, 400, 400)
	if r := rectOf(t, p, "u"); !near(r.H, 5*22) {
		t.Errorf("upright run = %v, want 5 cells of 22", r)
	}
}

// Each upright character is its own glyph run, turned back about the centre of
// its cell.
func TestUprightGlyphsPaintedOneByOne(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div style="writing-mode:vertical-rl;font:20px Liberation Sans;text-orientation:upright"><span>abc</span></div></body>`)
	runs := 0
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind == ItemGlyphRun {
			runs++
			if ids, _, _, _ := l.GlyphsOf(i); len(ids) != 1 {
				t.Errorf("run %d has %d glyphs, want 1", i, len(ids))
			}
		}
	}
	if runs != 3 {
		t.Errorf("glyph runs = %d, want 3", runs)
	}
}

// justify-content: right moves the items of a column container in a sideways
// writing mode to the physical right, which is its main-end side there (CSS
// Box Alignment 3 section 5.1, CSS Writing Modes 4 section 6.2).
func TestFlexJustifyRightInSidewaysColumn(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:flex;flex-direction:column;width:200px;margin-left:-100px;writing-mode:sideways-lr;justify-content:right"><div id=i style="width:100px;height:100px"></div></div></body>`, 400, 400)
	if r := rectOf(t, p, "i"); !near(r.X, 0) {
		t.Errorf("item = %v, want it at x 0, against the container's right edge", r)
	}
}

// Items with no baseline in a vertical-lr flex row line up on the left edge,
// their line-under side, when the text is sideways.
func TestFlexBaselineSynthesisVerticalLr(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:flex;writing-mode:vertical-lr;text-orientation:sideways;align-items:baseline"><div id=a style="width:100px;height:50px"></div><div id=b style="width:50px;height:50px"></div></div></body>`, 400, 400)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); !near(a.X, b.X) {
		t.Errorf("a = %v, b = %v, want the same left edge", a, b)
	}
}

// box-decoration-break: clone repeats the start and end edges of an inline box
// on every line it wraps over; in a vertical line the edges are the physical
// top and bottom ones (CSS Fragmentation 3 section 5.3).
func TestBoxDecorationBreakCloneVertical(t *testing.T) {
	pieces := func(mode string) []Rect {
		p := newTestPage(t, `<body style="margin:0;font:16px/20px Liberation Sans"><div style="writing-mode:vertical-rl;width:120px;height:120px"><span id=s style="box-decoration-break:`+mode+`;padding:10px 0">aaa bbb ccc ddd eee fff ggg hhh iii jjj kkk lll</span></div></body>`, 400, 300)
		return p.Rects(byID(t, p, "s"))
	}
	c, s := pieces("clone"), pieces("slice")
	if len(c) < 3 || len(s) < 3 {
		t.Fatalf("pieces: clone %v, slice %v, want at least three lines", c, s)
	}
	if d := c[1].H - s[1].H; !near(d, 20) {
		t.Errorf("middle piece is %v longer cloned than sliced, want both 10 px edges (20)", d)
	}
}
