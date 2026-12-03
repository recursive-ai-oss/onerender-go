package onerender

import (
	"strings"
	"testing"
)

// BenchmarkTypeTextarea types one character at a time into a textarea that
// already holds a page of text: the edit, the control refresh and the
// relayout of the field.
func BenchmarkTypeTextarea(b *testing.B) {
	src := `<body style="margin:0"><textarea id=t cols=60 rows=10>` + strings.Repeat("the quick brown fox jumps over the lazy dog\n", 20) + `</textarea><p>after</p>`
	p := newTestPage(b, src, 800, 600)
	ta := byID(b, p, "t")
	p.Focus(ta, FocusOptions{})
	p.KeyDown(KeyInput{Key: "End", Modifiers: ModControl})
	p.Layout()
	b.ReportAllocs()
	for b.Loop() {
		p.InsertText("x")
		p.Layout()
		if p.in().focus != ta {
			b.Fatal("focus lost while typing")
		}
	}
}

// BenchmarkDispatchDeep dispatches a bubbling event with a listener on every
// ancestor of a target 50 levels down.
func BenchmarkDispatchDeep(b *testing.B) {
	src := "<body>" + strings.Repeat("<div>", 50) + "<input id=c>"
	p := newTestPage(b, src, 400, 300)
	c := byID(b, p, "c")
	n := 0
	for id := c; id != NoNode && p.tree.valid(id); id = p.tree.nodes[id].parent {
		p.AddEventListener(id, "x", func(e *Event) { n++ }, ListenerOptions{})
		p.AddEventListener(id, "x", func(e *Event) { n++ }, ListenerOptions{Capture: true})
	}
	ev := &Event{Type: "x", Bubbles: true}
	b.ReportAllocs()
	for b.Loop() {
		p.DispatchEvent(c, ev)
	}
	if n == 0 {
		b.Fatal("no listener ran")
	}
}
