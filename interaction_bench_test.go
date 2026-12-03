package onerender

import "testing"

// BenchmarkDispatch dispatches a bubbling event from a leaf of the 1,000-node
// page through listeners on every ancestor.
func BenchmarkDispatch(b *testing.B) {
	p := benchPage(b, benchDoc(b, uiPageHTML(125)), 1000, 700)
	leaf := byID(b, p, "r50")
	n := 0
	for a := leaf; a != NoNode && p.Tree().valid(a); a = p.Tree().nodes[a].parent {
		p.AddEventListener(a, "ping", func(*Event) { n++ }, ListenerOptions{})
		p.AddEventListener(a, "ping", func(*Event) { n++ }, ListenerOptions{Capture: true})
	}
	ev := &Event{Type: "ping", Bubbles: true}
	p.DispatchEvent(leaf, ev)
	if n < 6 {
		b.Fatalf("only %d listeners ran", n)
	}
	b.ReportAllocs()
	for b.Loop() {
		p.DispatchEvent(leaf, &Event{Type: "ping", Bubbles: true})
	}
}

// BenchmarkHoverMove moves the pointer between two rows of the 1,000-node
// page: each move hit-tests, dispatches the enter and leave events,
// restyles the :hover rule and lays out.
func BenchmarkHoverMove(b *testing.B) {
	p := benchPage(b, benchDoc(b, uiPageHTML(125)), 1000, 700)
	ys := [2]float64{120, 300}
	move := func(i int) {
		p.Pointer(PointerInput{Action: PointerMove, X: 30, Y: ys[i&1]})
		p.Layout()
	}
	move(0)
	row := p.ElementFromPoint(30, ys[0])
	for c, _ := p.Tree().Attr(row, "class"); c != "row" && row != NoNode; c, _ = p.Tree().Attr(row, "class") {
		row = p.Tree().nodes[row].parent
	}
	if v, _ := p.ResolvedValue(row, "", "padding-left"); v != "20px" {
		b.Fatalf("hovered row padding-left = %q, want 20px", v)
	}
	full := benchPage(b, benchDoc(b, uiPageHTML(125)), 1000, 700)
	full.Pointer(PointerInput{Action: PointerMove, X: 30, Y: ys[0]})
	full.Layout()
	if x, y := dumpGeometry(p), dumpGeometry(full); x != y {
		b.Fatalf("hover geometry differs from a fresh page:\n%s", firstDiff(x, y))
	}
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		i++
		move(i)
	}
}

// BenchmarkWheelScroll turns the wheel over the 1,000-node page and runs the
// frame that follows: a wheel event, a scroll and the scroll event.
func BenchmarkWheelScroll(b *testing.B) {
	p := benchPage(b, benchDoc(b, uiPageHTML(125)), 1000, 700)
	p.Wheel(WheelInput{X: 30, Y: 300, DY: 40})
	if _, y := p.ScrollOffset(p.Tree().Root()); y != 40 {
		b.Fatalf("scrollTop = %v, want 40", y)
	}
	d := 40.0
	b.ReportAllocs()
	for b.Loop() {
		d = -d
		p.Wheel(WheelInput{X: 30, Y: 300, DY: d})
		p.Frame()
	}
}
