package onerender

import (
	"math"
	"strings"
	"testing"
)

const scrollDoc = `<!doctype html><body style="margin:0">
<div id=box style="width:200px;height:100px;overflow:auto;position:relative;border:2px solid;cursor:pointer">
<div style="height:300px;width:600px"></div><div id=mark style="height:50px;scroll-margin-top:10px"></div></div>
<div id=none style="display:none"></div>
<div id=tall style="height:1500px"></div>`

func TestSetInputOptionsDefaultsAndLineWheel(t *testing.T) {
	p := newTestPage(t, scrollDoc, 400, 300)
	p.SetInputOptions(InputOptions{}) // every zero takes its default
	if p.opts.DevicePixelRatio <= 0 {
		t.Fatal("device pixel ratio not positive")
	}
	box := byID(t, p, "box")
	p.Wheel(WheelInput{X: 50, Y: 50, DY: 1, Mode: WheelLine})
	if _, y := p.ScrollOffset(box); y != 40 {
		t.Errorf("default line = %v, want 40", y)
	}
	p.SetInputOptions(InputOptions{LineScrollPixels: 10, PageScrollFraction: 0.5})
	p.Wheel(WheelInput{X: 50, Y: 50, DY: 2, Mode: WheelLine})
	if _, y := p.ScrollOffset(box); y != 60 {
		t.Errorf("after two 10px lines = %v, want 60", y)
	}
	p.Wheel(WheelInput{X: 50, Y: 50, DY: 1, Mode: WheelPage})
	if _, y := p.ScrollOffset(box); y != 110 { // half of the 100px client height
		t.Errorf("after half a page = %v, want 110", y)
	}
}

func TestWheelChainsAndShiftAndCancel(t *testing.T) {
	p := newTestPage(t, scrollDoc, 400, 300)
	box := byID(t, p, "box")
	// Shift turns the vertical wheel into a horizontal one.
	p.Wheel(WheelInput{X: 50, Y: 50, DY: 30, Modifiers: ModShift})
	if x, _ := p.ScrollOffset(box); x != 30 {
		t.Errorf("shift+wheel scrollLeft = %v, want 30", x)
	}
	// A scroller at its end hands the wheel to the viewport.
	p.ScrollTo(box, 0, 1e6)
	p.Wheel(WheelInput{X: 50, Y: 50, DY: 100})
	if _, y := p.ScrollOffset(p.Tree().Root()); y != 100 {
		t.Errorf("viewport scrolled %v, want 100", y)
	}
	// A blocking listener that cancels the wheel stops the scroll.
	_, before := p.ScrollOffset(p.Tree().Root())
	p.AddEventListener(byID(t, p, "tall"), "wheel", func(e *Event) { e.PreventDefault() }, ListenerOptions{Blocking: true})
	p.Wheel(WheelInput{X: 50, Y: 250, DY: 50})
	if _, y := p.ScrollOffset(p.Tree().Root()); y != before {
		t.Errorf("a cancelled wheel scrolled %v -> %v", before, y)
	}
}

func TestResizeKeepsInvalidValuesAndFrameDedupes(t *testing.T) {
	p := newTestPage(t, scrollDoc, 400, 300)
	p.Resize(-1, math.NaN(), 0)
	if w, h := p.Viewport(); w != 400 || h != 300 || p.DevicePixelRatio() != p.opts.DevicePixelRatio {
		t.Errorf("invalid resize changed the page: %v x %v", w, h)
	}
	p.Resize(0, 0, 2)
	if p.DevicePixelRatio() != 2 {
		t.Errorf("dpr = %v", p.DevicePixelRatio())
	}
	var n int
	box := byID(t, p, "box")
	p.AddEventListener(box, "scroll", func(e *Event) {
		n++
		if e.Bubbles {
			t.Error("an element's scroll event bubbles")
		}
	}, ListenerOptions{})
	var doc int
	p.AddEventListener(NodeDocument, "scroll", func(e *Event) { doc++ }, ListenerOptions{})
	p.ScrollTo(box, 0, 20)
	p.ScrollTo(box, 0, 30)
	p.ScrollTo(p.Tree().Root(), 0, 10)
	if n != 0 {
		t.Fatal("scroll event before the frame")
	}
	p.Frame()
	p.Frame()
	if n != 1 || doc != 1 {
		t.Errorf("scroll events: element %d, document %d, want 1 each", n, doc)
	}
	p.ScrollTo(box, 0, 30) // no change: no event
	p.Frame()
	if n != 1 {
		t.Errorf("an unchanged scroll fired an event")
	}
}

func TestScrollIntoViewHonoursMarginAndNests(t *testing.T) {
	p := newTestPage(t, scrollDoc, 400, 300)
	p.ScrollIntoView(byID(t, p, "mark"))
	// mark sits 300px into the box; scroll-margin-top 10px.
	if _, y := p.ScrollOffset(byID(t, p, "box")); y != 290 && y != 250 {
		t.Errorf("box scrollTop = %v", y)
	}
	p.ScrollIntoView(byID(t, p, "tall"))
	if _, y := p.ScrollOffset(p.Tree().Root()); y <= 0 {
		t.Errorf("viewport did not scroll to the tall box: %v", y)
	}
	p.ScrollIntoView(byID(t, p, "none")) // no box: a no-op
	p.ScrollIntoView(NoNode)
}

func TestElementMetricsAndCursor(t *testing.T) {
	p := newTestPage(t, scrollDoc, 400, 300)
	if _, ok := p.ElementMetrics(byID(t, p, "none")); ok {
		t.Error("a display:none element has metrics")
	}
	m, ok := p.ElementMetrics(byID(t, p, "box"))
	if !ok || m.OffsetWidth != 204 || m.OffsetHeight != 104 || m.ClientLeft != 2 || m.ScrollHeight != 350 {
		t.Errorf("box metrics = %+v", m)
	}
	m, _ = p.ElementMetrics(byID(t, p, "mark"))
	if m.OffsetParent != byID(t, p, "box") || m.OffsetTop != 300 {
		t.Errorf("mark offset parent %v top %d", m.OffsetParent, m.OffsetTop)
	}
	if c, ok := p.CursorAt(50, 50); !ok || c.Kind != "pointer" {
		t.Errorf("cursor in the box = %+v, %v", c, ok)
	}
	if _, ok := p.CursorAt(-5, -5); ok {
		t.Error("a point outside the page has a cursor")
	}
	if _, ok := p.CursorAt(math.NaN(), 1); ok {
		t.Error("NaN has a cursor")
	}
}

func TestPointerEventOrder(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=a style="height:50px"><button id=b style="width:80px;height:30px">x</button></div>`, 300, 200)
	var seen []string
	p.SetEventObserver(func(e *Event) {
		seen = append(seen, e.Type)
	})
	p.Pointer(PointerInput{Action: PointerMove, X: 10, Y: 10})
	p.Pointer(PointerInput{Action: PointerDown, X: 10, Y: 10})
	p.Pointer(PointerInput{Action: PointerUp, X: 10, Y: 10})
	got := strings.Join(seen, " ")
	for _, want := range []string{"pointerover", "pointerenter", "mouseover", "pointermove", "mousemove", "pointerdown", "mousedown", "pointerup", "mouseup", "click"} {
		if !strings.Contains(" "+got+" ", " "+want+" ") {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if i, j := strings.Index(got, "pointerdown"), strings.Index(got, "mousedown"); i > j {
		t.Errorf("mousedown before pointerdown: %s", got)
	}
}

// Where nothing sets a cursor the kind is auto, left to the host (browsers
// report it so); an explicit default stays default.
func TestCursorAutoStaysAuto(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}#d{cursor:default;height:20px}</style><div id=d></div><div style="height:20px"></div>`, 100, 100)
	if c, _ := p.CursorAt(5, 10); c.Kind != "default" {
		t.Errorf("explicit default reads %q", c.Kind)
	}
	if c, _ := p.CursorAt(5, 30); c.Kind != "auto" {
		t.Errorf("unset cursor reads %q, want auto", c.Kind)
	}
}
