package onerender

import (
	"fmt"
	"slices"
	"testing"
)

// The resize event comes with the frame, once, only for a size listeners have
// not seen, and before the scroll events the new size causes.
func TestResizeEvent(t *testing.T) {
	p := NewPage(Options{Width: 800, Height: 600})
	var got []string
	p.AddEventListener(NodeWindow, EventResize, func(e *Event) {
		w, h := p.Viewport()
		got = append(got, fmt.Sprint("resize ", w, "x", h))
	}, ListenerOptions{})
	expect := func(step string, want ...string) {
		t.Helper()
		got = nil
		p.Frame()
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", step, got, want)
		}
	}
	p.Resize(700, 500, 1) // before there is anything to see
	if err := p.LoadDocument(parseHTML(t, `<!doctype html><body style="margin:0;height:2000px"><div id=s style="height:50vh;overflow:auto"><div style="height:1000px"></div></div>`)); err != nil {
		t.Fatal(err)
	}
	expect("first layout")
	var box NodeID
	for i := 1; i < p.Tree().Len(); i++ {
		if v, _ := p.Tree().Attr(NodeID(i), "id"); v == "s" {
			box = NodeID(i)
		}
	}
	p.AddEventListener(box, EventScroll, func(*Event) { got = append(got, "scroll box") }, ListenerOptions{})
	p.AddEventListener(NodeDocument, EventScroll, func(e *Event) {
		if e.Target == NodeDocument {
			got = append(got, "scroll document")
		}
	}, ListenerOptions{})
	p.Resize(700, 500, 1)
	expect("same size")
	p.Resize(700, 500, 2)
	expect("ratio alone")
	p.Resize(900, 900, 2)
	p.Resize(700, 500, 2)
	expect("changed and back")
	p.Resize(900, 500, 2)
	p.Resize(900, 600, 2)
	expect("two changes", "resize 900x600")
	expect("next frame")
	p.ScrollTo(p.Tree().Root(), 0, 1400)
	p.ScrollTo(box, 0, 700)
	expect("scrolled", "scroll document", "scroll box")
	p.Resize(900, 1200, 2)
	expect("clamped", "resize 900x1200", "scroll box", "scroll document")
}
