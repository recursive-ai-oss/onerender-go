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

// A slider's thumb starts at the inline-start end of its track: the top of a
// vertical line, the bottom of a sideways-lr line or a right-to-left vertical
// one (CSS Writing Modes 4 section 3.1).
func TestVerticalRangeThumbFollowsInlineAxis(t *testing.T) {
	for _, c := range []struct {
		style string
		atTop bool
	}{
		{"writing-mode:vertical-lr", true},
		{"writing-mode:vertical-rl", true},
		{"writing-mode:vertical-lr;direction:rtl", false},
		{"writing-mode:sideways-lr", false},
		{"writing-mode:sideways-lr;direction:rtl", true},
	} {
		p := newTestPage(t, `<body style="margin:8px"><input id=i type=range min=0 max=100 value=10 style="`+c.style+`"></body>`, 400, 400)
		box := rectOf(t, p, "i")
		th, ok := p.ControlPart(byIDNoFail(p, "i"), ControlPartSliderThumb)
		if !ok {
			t.Fatalf("%s: no thumb", c.style)
		}
		if box.H < 100 || th.W != 16 {
			t.Fatalf("%s: slider %v thumb %v, want a tall slider", c.style, box, th)
		}
		if top := th.Y-box.Y < 0.2*box.H; top != c.atTop {
			t.Errorf("%s: thumb %v in %v, at top = %v, want %v", c.style, th, box, top, c.atTop)
		}
	}
}

// With appearance: none a progress bar still paints its track and value, and
// the value fills from the inline-start side of the bar.
func TestProgressWithoutAppearanceFills(t *testing.T) {
	fill := func(style string) Rect {
		p, l := paintPage(t, `<body style="margin:8px"><progress id=g value=70 max=100 style="appearance:none;`+style+`"></progress></body>`)
		var last Rect
		n := 0
		for i := 0; i < l.Len(); i++ {
			if it := l.Item(i); it.Node == byIDNoFail(p, "g") && it.Kind == ItemFillRoundedRect {
				last, n = it.Rect, n+1
			}
		}
		if n != 2 {
			t.Fatalf("%s: %d fills, want a track and a value", style, n)
		}
		return last
	}
	ltr, rtl := fill(""), fill("direction:rtl")
	if ltr.X >= rtl.X || ltr.W != rtl.W {
		t.Errorf("value ltr %v, rtl %v: want it on the left, then on the right", ltr, rtl)
	}
	up, down := fill("writing-mode:vertical-lr"), fill("writing-mode:vertical-lr;direction:rtl")
	// A vertical bar is painted turned, so its inline axis is the x axis of
	// the items.
	if up.X >= down.X {
		t.Errorf("value vertical %v, rtl %v: want it at the start, then at the end", up, down)
	}
}

// Inline boxes and atomic boxes paint in the order of the line, not of their
// positions: a negative margin that moves a later label over an earlier box
// leaves the label on top (CSS 2.2 appendix E, 7.2.1.4).
func TestLaterInlineBoxPaintsOverEarlierControl(t *testing.T) {
	for _, mode := range []string{"horizontal-tb", "vertical-lr"} {
		margin := "margin-left:-30px"
		if mode != "horizontal-tb" {
			margin = "margin-top:-30px"
		}
		p, l := paintPage(t, `<body style="margin:8px"><div style="writing-mode:`+mode+`"><input type=radio id=r checked> <label id=l style="background:red;`+margin+`">hello</label></div></body>`)
		radio := itemsOf(p, l, "r", ItemFillRoundedRect)
		label := itemsOf(p, l, "l", ItemFillRect)
		if len(radio) == 0 || len(label) == 0 {
			t.Fatalf("%s: radio items %v, label items %v", mode, radio, label)
		}
		if label[0] < radio[len(radio)-1] {
			t.Errorf("%s: label background painted at %d, before the radio at %v", mode, label[0], radio)
		}
	}
}

// A radio button in sideways vertical-lr text sits on its left border edge,
// where the text has its baseline: the label starts about the font's descent
// to the left of it (observed in browsers: 3px at 16px).
func TestRadioSitsOnSidewaysBaseline(t *testing.T) {
	p := newTestPage(t, `<body style="margin:8px"><div style="writing-mode:vertical-lr;text-orientation:sideways"><input type=radio id=r checked> <label id=l>Baseline</label></div></body>`, 400, 400)
	r, l := rectOf(t, p, "r"), rectOf(t, p, "l")
	if d := r.X - l.X; d < 2 || d > 4.5 {
		t.Errorf("radio %v, label %v: the radio starts %.1f right of the label, want about 3", r, l, d)
	}
}

// A block of another flow beside floats of a vertical container keeps its
// column and starts below the float along the container's inline axis; it
// does not move on to the next column when it is too long to fit there
// (observed in browsers).
func TestOrthogonalBlockSitsBesideFloat(t *testing.T) {
	p := newTestPage(t, `<html style="writing-mode:vertical-rl"><body style="margin:8px"><p><img width=300 height=36></p><div id=a style="width:100px;background:blue;float:left;height:25%">&nbsp;</div><div id=b style="width:100px;clear:left;float:left;height:50%">&nbsp;</div><div id=c style="width:100px;height:75%;writing-mode:horizontal-tb">&nbsp;</div></body></html>`, 800, 600)
	a, c := rectOf(t, p, "a"), rectOf(t, p, "c")
	if c.X != a.X || c.Y != a.Y+a.H {
		t.Errorf("block %v, float %v: want it in the float's column, below the float", c, a)
	}
}

// A percentage inline size of a box in a flow of its own resolves against the
// container, not against the room the floats beside it leave (CSS Writing
// Modes 4 section 7.3; CSS 2.2 section 10.2).
func TestSidewaysBlockPercentIgnoresFloatRoom(t *testing.T) {
	p := newTestPage(t, `<html style="writing-mode:vertical-lr"><head><style>div{block-size:100px}</style></head><body style="margin:8px"><p><img width=300 height=36></p><div id=a style="float:left;inline-size:50%">&nbsp;</div><div id=b style="clear:left;float:left;inline-size:25%">&nbsp;</div><div id=c style="inline-size:75%;writing-mode:sideways-lr">&nbsp;</div></body></html>`, 800, 600)
	b, c := rectOf(t, p, "b"), rectOf(t, p, "c")
	if c.H != 438 || c.Y != b.Y+b.H {
		t.Errorf("block %v, float %v: want 438 tall, below the float", c, b)
	}
}
