package onerender

import (
	"strings"
	"testing"
)

// A page with a red block, a scrollable frame (content 400 px tall, two
// inputs) and a field after it.
const interactiveFramePage = `<body style="margin:0">` +
	`<div id=red style="width:50px;height:20px;background:#c00"></div>` +
	`<input id=before style="display:block;width:50px;height:20px;border:0;padding:0">` +
	`<iframe id=fr style="display:block;border:0;width:120px;height:80px" srcdoc="<body style='margin:0'>` +
	`<div id=inner style='width:50px;height:20px;background:#00c'></div>` +
	`<input id=in1 style='display:block;width:50px;height:20px;border:0;padding:0'>` +
	`<input id=in2 style='display:block;width:50px;height:20px;border:0;padding:0'>` +
	`<div id=tall style='height:400px'></div>"></iframe>` +
	`<input id=after style="display:block;width:50px;height:20px;border:0;padding:0">`

func TestHitTestEntersFrames(t *testing.T) {
	p := newTestPage(t, interactiveFramePage, 300, 300)
	fr := byID(t, p, "fr")
	child := p.FrameDocument(fr)
	if child == nil {
		t.Fatal("no nested document")
	}
	inner := byID(t, child, "inner")

	// The frame starts at y=40 (red 20 + input 20).
	res, ok := p.HitTest(10, 50)
	if !ok || res.Document != child || res.Frame != fr || res.Element != inner {
		t.Fatalf("hit in frame: %+v ok=%v, want element %d of the nested page", res, ok, inner)
	}
	if res.LocalX != 10 || res.LocalY != 10 {
		t.Errorf("local point (%v,%v), want (10,10) in the nested element", res.LocalX, res.LocalY)
	}
	if gx, gy := child.ClientToRoot(res.LocalX, res.LocalY); gx != 10 || gy != 50 {
		t.Errorf("ClientToRoot of the local point = (%v,%v)", gx, gy)
	}
	if r, ok := child.BoundingClientRect(inner); !ok {
		t.Error("no rect")
	} else if rx, ry := child.ClientToRoot(r.X, r.Y); rx != 0 || ry != 40 {
		t.Errorf("nested element maps to (%v,%v) in the root, want (0,40)", rx, ry)
	}

	// Outside the frame the result is the embedder's own.
	res, ok = p.HitTest(10, 10)
	if !ok || res.Document != nil || res.Frame != NoNode || res.Element != byID(t, p, "red") {
		t.Errorf("hit outside the frame: %+v", res)
	}
	// ElementFromPoint stays in the embedder's document: it answers the frame.
	if got := p.ElementFromPoint(10, 50); got != fr {
		t.Errorf("ElementFromPoint = %d, want the frame element %d", got, fr)
	}
	if e, id := child.Embedder(); e != p || id != fr {
		t.Errorf("Embedder = %p %d", e, id)
	}
}

func TestPointerEventsStayInTheNestedDocument(t *testing.T) {
	p := newTestPage(t, interactiveFramePage, 300, 300)
	fr := byID(t, p, "fr")
	child := p.FrameDocument(fr)
	inner := byID(t, child, "inner")
	var outer, inside []string
	for _, typ := range []string{"mousemove", "pointermove", "mousedown", "click", "mouseover", "mouseenter"} {
		typ := typ
		p.AddEventListener(fr, typ, func(e *Event) { outer = append(outer, typ) }, ListenerOptions{})
		p.AddEventListener(fr, typ, func(e *Event) { outer = append(outer, "capture-"+typ) }, ListenerOptions{Capture: true})
		child.AddEventListener(inner, typ, func(e *Event) {
			if e.Target != inner || e.ClientX != 10 || e.ClientY != 10 {
				t.Errorf("%s in the nested document: target %d client (%v,%v)", typ, e.Target, e.ClientX, e.ClientY)
			}
			inside = append(inside, typ)
		}, ListenerOptions{})
	}
	p.Pointer(PointerInput{Action: PointerMove, X: 10, Y: 50})
	p.Pointer(PointerInput{Action: PointerDown, X: 10, Y: 50})
	p.Pointer(PointerInput{Action: PointerUp, X: 10, Y: 50})
	if got := strings.Join(inside, ","); !strings.Contains(got, "mousemove") || !strings.Contains(got, "click") || !strings.Contains(got, "mousedown") {
		t.Errorf("nested listeners saw %q", got)
	}
	for _, o := range outer {
		switch o {
		case "mouseover", "mouseenter", "capture-mouseover", "capture-mouseenter":
		default:
			t.Errorf("the embedder's frame element saw %q: events in the nested document do not propagate out", o)
		}
	}
	if !p.Hovered(fr) {
		t.Error("the frame element is not :hover while the pointer is over its document")
	}
	// Leaving the frame ends the nested hover.
	p.Pointer(PointerInput{Action: PointerMove, X: 10, Y: 10})
	if child.Hovered(inner) {
		t.Error("the nested element is still hovered after the pointer left the frame")
	}
	if p.Hovered(fr) {
		t.Error("the frame element is still hovered")
	}
}

func TestFocusMovesIntoFramesAndBack(t *testing.T) {
	p := newTestPage(t, interactiveFramePage, 300, 300)
	fr := byID(t, p, "fr")
	child := p.FrameDocument(fr)
	before, after := byID(t, p, "before"), byID(t, p, "after")
	in1, in2 := byID(t, child, "in1"), byID(t, child, "in2")
	var log []string
	child.AddEventListener(in1, "focus", func(*Event) { log = append(log, "focus1") }, ListenerOptions{})
	child.AddEventListener(in1, "blur", func(*Event) { log = append(log, "blur1") }, ListenerOptions{})
	p.AddEventListener(before, "blur", func(*Event) { log = append(log, "blurBefore") }, ListenerOptions{})

	p.Focus(before, FocusOptions{})
	tab := func(shift bool) {
		m := Modifiers(0)
		if shift {
			m = ModShift
		}
		p.KeyDown(KeyInput{Key: "Tab", Modifiers: m})
	}
	tab(false)
	if child.Focused() != in1 || p.Focused() != fr {
		t.Fatalf("after Tab: nested focus %d (want %d), embedder focus %d (want frame %d)", child.Focused(), in1, p.Focused(), fr)
	}
	tab(false)
	if child.Focused() != in2 {
		t.Fatalf("second Tab: nested focus %d, want %d", child.Focused(), in2)
	}
	tab(false)
	if p.Focused() != after || child.Focused() != NoNode {
		t.Fatalf("third Tab: embedder focus %d (want %d), nested focus %d", p.Focused(), after, child.Focused())
	}
	tab(true)
	if child.Focused() != in2 || p.Focused() != fr {
		t.Fatalf("Shift+Tab back: nested focus %d, want the last stop %d", child.Focused(), in2)
	}
	tab(true)
	tab(true)
	if p.Focused() != before {
		t.Fatalf("Shift+Tab out of the front: focus %d, want %d", p.Focused(), before)
	}
	if got := strings.Join(log, ","); got != "blurBefore,focus1,blur1" && !strings.HasPrefix(got, "blurBefore,focus1,blur1") {
		t.Errorf("focus event order %q", got)
	}

	// Keys go to the document that holds focus.
	var keys []NodeID
	child.AddEventListener(in1, "keydown", func(e *Event) { keys = append(keys, e.Target) }, ListenerOptions{})
	p.AddEventListener(before, "keydown", func(e *Event) { keys = append(keys, -9) }, ListenerOptions{})
	tab(false)
	keys = keys[:0]
	p.KeyDown(KeyInput{Key: "x"})
	p.InsertText("hi")
	if len(keys) != 1 || keys[0] != in1 {
		t.Errorf("key events went to %v, want the nested input only", keys)
	}
	if s, _ := child.State(in1); s.Value != "xhi" {
		t.Errorf("text typed into the nested field: %q", s.Value)
	}

	// A press outside takes focus back.
	p.Pointer(PointerInput{Action: PointerDown, X: 10, Y: 5})
	p.Pointer(PointerInput{Action: PointerUp, X: 10, Y: 5})
	if child.Focused() != NoNode {
		t.Errorf("nested focus %d after a press outside", child.Focused())
	}
	// A press inside gives it to the frame.
	p.Pointer(PointerInput{Action: PointerDown, X: 10, Y: 65})
	p.Pointer(PointerInput{Action: PointerUp, X: 10, Y: 65})
	if p.Focused() != fr {
		t.Errorf("embedder focus %d after a press in the frame, want the frame element", p.Focused())
	}
}

func TestWheelScrollsTheFrameThenChains(t *testing.T) {
	src := `<body style="margin:0"><iframe id=fr style="display:block;border:0;width:120px;height:80px" srcdoc="<body style='margin:0'><div style='height:200px'></div>"></iframe><div style="height:1000px"></div>`
	p := newTestPage(t, src, 300, 200)
	fr := byID(t, p, "fr")
	child := p.FrameDocument(fr)
	root := child.Tree().Root()
	var outer int
	p.AddEventListener(p.Tree().Root(), "wheel", func(*Event) { outer++ }, ListenerOptions{})
	p.AddEventListener(NodeWindow, "wheel", func(*Event) { outer++ }, ListenerOptions{})
	if ch := p.Wheel(WheelInput{X: 10, Y: 10, DY: 50}); ch == ChangeNone {
		t.Error("a scroll of the nested document reported no change")
	}
	if _, y := child.ScrollOffset(child.Tree().Root()); y != 50 {
		t.Errorf("nested scroll = %v, want 50", y)
	}
	if _, y := p.ScrollOffset(p.Tree().Root()); y != 0 {
		t.Errorf("the embedder scrolled to %v while the frame could scroll", y)
	}
	if outer != 0 {
		t.Errorf("the embedder's listeners saw %d wheel events for a turn over the frame", outer)
	}
	p.Wheel(WheelInput{X: 10, Y: 10, DY: 500}) // to the end of the frame (120 px of range)
	if _, y := child.ScrollOffset(root); y != 120 {
		t.Errorf("nested scroll = %v, want its maximum 120", y)
	}
	p.Wheel(WheelInput{X: 10, Y: 10, DY: 30}) // the frame is at its end: the page scrolls
	if _, y := p.ScrollOffset(p.Tree().Root()); y != 30 {
		t.Errorf("embedder scroll = %v, want 30 chained from the frame", y)
	}
	// A canceled wheel in the nested document stops the scroll altogether.
	inner := child.Tree().Root()
	_ = inner
	child.AddEventListener(NodeWindow, "wheel", func(e *Event) { e.PreventDefault() }, ListenerOptions{Blocking: true})
	child.ScrollTo(root, 0, 0)
	p.Wheel(WheelInput{X: 10, Y: 10, DY: 40})
	if _, y := child.ScrollOffset(root); y != 0 {
		t.Errorf("nested scroll = %v after a cancelled wheel", y)
	}
}

func TestScrollIntoViewReachesThroughFrames(t *testing.T) {
	src := `<body style="margin:0"><div style="height:300px"></div><iframe id=fr style="display:block;border:0;width:120px;height:80px" srcdoc="<body style='margin:0'><div style='height:200px'></div><div id=t style='height:10px'></div><div style='height:200px'></div>"></iframe><div style="height:1000px"></div>`
	p := newTestPage(t, src, 300, 200)
	child := p.FrameDocument(byID(t, p, "fr"))
	child.ScrollIntoView(byID(t, child, "t"))
	if _, y := child.ScrollOffset(child.Tree().Root()); y != 200 {
		t.Errorf("nested scroll = %v, want 200", y)
	}
	if _, y := p.ScrollOffset(p.Tree().Root()); y != 300 {
		t.Errorf("embedder scroll = %v, want 300 so the frame shows", y)
	}
}

func TestFrameZoomScalesTheDocument(t *testing.T) {
	src := `<body style="margin:0"><iframe id=fr style="display:block;border:0;width:64px;height:64px;zoom:2" srcdoc="<body style='margin:10px'><div id=d style='width:20px;height:10px'></div>"></iframe>`
	p := newTestPage(t, src, 300, 200)
	child := p.FrameDocument(byID(t, p, "fr"))
	r, ok := child.BoundingClientRect(byID(t, child, "d"))
	if !ok || r.X != 20 || r.W != 40 || r.H != 20 {
		t.Errorf("zoomed frame content rect = %+v, want x 20, 40 by 20", r)
	}
	// The content box is 128 wide: the embedded viewport is as wide.
	if child.opts.Width != 128 {
		t.Errorf("viewport width %v, want 128", child.opts.Width)
	}
}

func TestFragmentNavigationHonoursSnapAlign(t *testing.T) {
	doc := `<body style="margin:0"><style>html{scroll-padding:10px 0 0}#t{scroll-snap-align:center}div{height:20px}</style>` +
		`<div></div><div></div><div></div><div></div><div></div><div></div><div id=t></div><div></div><div></div><div></div><div></div><div></div><div></div>`
	p := NewPage(Options{Width: 200, Height: 200, Fonts: loadTestFonts(t), Documents: func(a string) (string, bool) { return doc, true }, BaseURL: "https://x.test/"})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><iframe id=fr src="d.html#t" style="display:block;border:0;width:100px;height:80px">`)); err != nil {
		t.Fatal(err)
	}
	child := p.FrameDocument(byID(t, p, "fr"))
	// The target spans 120..140; the snapport is 10..80 with its center at 45:
	// centering puts the scroll offset at 130-45 = 85.
	if _, y := child.ScrollOffset(child.Tree().Root()); y != 85 {
		t.Errorf("scroll after navigating to #t = %v, want 85", y)
	}
}

// playFrames drives a page with nested documents by bytes: pointer, wheel and
// key input, hit tests and focus, then returns a trace of what came back.
func playFrames(tb testing.TB, data []byte) string {
	p := NewPage(Options{Width: 200, Height: 200, Fonts: loadTestFonts(tb), BaseURL: "https://x.test/",
		Documents: func(a string) (string, bool) {
			return `<body style="margin:3px"><input><div style="height:300px"></div><iframe src="b.html" style="width:60px;height:40px"></iframe><input>`, true
		}})
	if err := p.LoadDocument(parseHTML(tb, `<body style="margin:0"><input><iframe src="a.html" style="display:block;width:150px;height:120px;zoom:1.5"></iframe><div style="height:400px"></div><iframe srcdoc="<input><p>x" style="width:50px;height:50px"></iframe>`)); err != nil {
		tb.Fatal(err)
	}
	var b strings.Builder
	log := func(e *Event) { b.WriteString(e.Type + ":" + string(rune('0'+e.Target%10)) + " ") }
	for _, typ := range []string{"click", "wheel", "focus", "keydown", "mouseover"} {
		p.AddEventListener(NodeWindow, typ, log, ListenerOptions{})
	}
	for i := 0; i+3 < len(data) && i < 400; i += 4 {
		x, y := float64(data[i+1])*1.2-20, float64(data[i+2])*1.2-20
		switch data[i] % 8 {
		case 0:
			p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
		case 1:
			p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
		case 2:
			p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
		case 3:
			p.Wheel(WheelInput{X: x, Y: y, DY: float64(int(data[i+3]) - 100)})
		case 4:
			p.KeyDown(KeyInput{Key: "Tab", Modifiers: Modifiers(data[i+3]&1) * ModShift})
		case 5:
			p.KeyDown(KeyInput{Key: string(rune('a' + data[i+3]%26))})
		case 6:
			if r, ok := p.HitTest(x, y); ok {
				b.WriteString("hit")
				if r.Document != nil {
					b.WriteString("*")
					if r.Document.Tree().valid(r.Element) == false || r.Frame == NoNode {
						tb.Fatalf("hit %+v names no element or frame", r)
					}
				}
			}
		case 7:
			p.Pointer(PointerInput{Action: PointerLeave})
		}
		if _, y := p.ScrollOffset(p.Tree().Root()); y < 0 {
			tb.Fatal("negative scroll")
		}
	}
	p.Layout()
	return b.String()
}

// FuzzFrameInput plays random input over a page with nested documents,
// themselves nesting a frame: nothing panics and a second play gives the same
// event stream.
func FuzzFrameInput(f *testing.F) {
	f.Add([]byte{0, 40, 40, 0, 1, 40, 40, 0, 2, 40, 40, 0, 3, 50, 50, 20, 4, 0, 0, 0, 4, 0, 0, 1})
	f.Add([]byte{1, 60, 90, 0, 3, 60, 90, 150, 3, 60, 90, 250, 6, 60, 90, 0, 5, 0, 0, 3, 7, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1200 {
			data = data[:1200]
		}
		if a, b := playFrames(t, data), playFrames(t, data); a != b {
			t.Fatal("two plays of the same steps differ")
		}
	})
}

func TestFrameInputStaysBoundedOnSelfEmbedding(t *testing.T) {
	p := NewPage(Options{Width: 200, Height: 200, Fonts: loadTestFonts(t), BaseURL: "https://x.test/",
		Documents: func(string) (string, bool) {
			return `<body style="margin:0"><input><iframe src="self.html" style="display:block;border:0;width:150px;height:150px"></iframe><input>`, true
		}})
	if err := p.LoadDocument(parseHTML(t, `<iframe src="self.html" style="display:block;border:0;width:180px;height:180px"></iframe>`)); err != nil {
		t.Fatal(err)
	}
	res, ok := p.HitTest(100, 100)
	if !ok || res.Document == nil {
		t.Fatalf("no nested hit: %+v", res)
	}
	depth := 0
	for q := res.Document; q != nil; depth++ {
		q, _ = q.Embedder()
	}
	if depth > maxFrameDepth+1 {
		t.Errorf("hit reached depth %d", depth)
	}
	for i := 0; i < 20; i++ {
		p.KeyDown(KeyInput{Key: "Tab"})
	}
	p.Pointer(PointerInput{Action: PointerDown, X: 100, Y: 100})
	p.Wheel(WheelInput{X: 100, Y: 100, DY: 10})
}
