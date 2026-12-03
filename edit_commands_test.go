package onerender

import (
	"math"
	"testing"
)

func editPage(t *testing.T) (*Page, NodeID, *memClipboard) {
	p := newTestPage(t, `<body style="margin:8px;font:16px Liberation Sans"><input id=i value="hello world"><textarea id=ro readonly>fixed</textarea>`, 400, 200)
	clip := &memClipboard{}
	p.SetClipboard(clip)
	id := byID(t, p, "i")
	p.Focus(id, FocusOptions{})
	return p, id, clip
}

func TestDirectEditingCommands(t *testing.T) {
	p, id, clip := editPage(t)
	p.SelectAll()
	if st, _ := p.State(id); st.SelectionStart != 0 || st.SelectionEnd != 11 {
		t.Fatalf("SelectAll left %d..%d", st.SelectionStart, st.SelectionEnd)
	}
	if !p.Cut() || clip.s != "hello world" {
		t.Fatalf("Cut: clipboard %q", clip.s)
	}
	if st, _ := p.State(id); st.Value != "" {
		t.Fatalf("value after cut %q", st.Value)
	}
	if !p.Paste() {
		t.Fatal("Paste refused")
	}
	if st, _ := p.State(id); st.Value != "hello world" {
		t.Fatalf("value after paste %q", st.Value)
	}
	if !p.Undo() {
		t.Fatal("Undo refused")
	}
	if st, _ := p.State(id); st.Value != "" {
		t.Fatalf("value after undo %q", st.Value)
	}
	if !p.Redo() {
		t.Fatal("Redo refused")
	}
	if st, _ := p.State(id); st.Value != "hello world" {
		t.Fatalf("value after redo %q", st.Value)
	}
	if p.Redo() {
		t.Fatal("Redo with nothing to redo reports true")
	}
	p.SelectAll()
	clip.s = ""
	if !p.Copy() || clip.s != "hello world" {
		t.Fatalf("Copy: %q", clip.s)
	}
}

func TestEditingCommandsRespectReadOnlyAndCancel(t *testing.T) {
	p, _, clip := editPage(t)
	ro := byID(t, p, "ro")
	p.Focus(ro, FocusOptions{})
	p.SelectAll()
	if p.Cut() && clip.s != "fixed" {
		t.Fatalf("clipboard %q", clip.s)
	}
	if st, _ := p.State(ro); st.Value != "fixed" {
		t.Fatalf("a read-only control lost text: %q", st.Value)
	}
	if p.Paste() || p.Undo() {
		t.Fatal("read-only control edited")
	}
	p.Blur()
	if p.Paste() || p.Cut() || p.Undo() || p.Redo() {
		t.Fatal("commands with no focused control reported success")
	}
}

func TestCompositionState(t *testing.T) {
	p, id, _ := editPage(t)
	if p.IsComposing() {
		t.Fatal("composing before anything")
	}
	if _, ok := p.CompositionRect(); ok {
		t.Fatal("composition rect without composition")
	}
	p.SetSelectionRange(id, 5, 5, false)
	if !p.CompositionStart() || p.CompositionStart() {
		t.Fatal("CompositionStart must open once")
	}
	p.CompositionUpdate("ab", 1)
	c, ok := p.Composition()
	if !ok || !p.IsComposing() || c.Start != 5 || c.End != 7 || c.Text != "ab" || c.Caret != 1 {
		t.Fatalf("composition %+v ok=%v", c, ok)
	}
	r, ok := p.CompositionRect()
	if !ok || r.W < 1 || r.H < 8 {
		t.Fatalf("composition rect %v", r)
	}
	caret, _ := p.CaretRect()
	if caret.X <= r.X || caret.X >= r.X+r.W+1 {
		t.Fatalf("caret %v is outside the composition %v", caret, r)
	}
	p.CompositionCommit("ab")
	if p.IsComposing() {
		t.Fatal("still composing")
	}
}

func TestNextCaretBlinkTime(t *testing.T) {
	p, _, _ := editPage(t)
	p.SetTime(1200)
	p.InsertText("x") // an edit shows the caret at once
	if got := p.NextCaretBlinkTime(1200); got != 1700 {
		t.Fatalf("next toggle %v, want 1700", got)
	}
	if got := p.NextCaretBlinkTime(1700); got != 2200 {
		t.Fatalf("at the toggle the next one is a half period on, got %v", got)
	}
	p.SetTime(1700)
	if p.CaretVisible() {
		t.Fatal("caret visible during the off phase")
	}
	p.Blur()
	if !math.IsInf(p.NextCaretBlinkTime(0), 1) {
		t.Fatal("no caret should give +Inf")
	}
}

func TestHitTestLocalCoordinatesAndText(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><div id=d style="margin:10px 0 0 20px;width:100px;height:40px;padding:4px;transform:translate(7px,3px)">Hello</div>`, 300, 200)
	d := byID(t, p, "d")
	r, _ := p.BoundingClientRect(d)
	h, ok := p.HitTest(r.X+12, r.Y+9)
	if !ok || h.Element != d {
		t.Fatalf("hit %+v ok=%v", h, ok)
	}
	if math.Abs(h.LocalX-12) > 1e-6 || math.Abs(h.LocalY-9) > 1e-6 {
		t.Fatalf("local (%v, %v), want (12, 9) in the box's own space despite the transform", h.LocalX, h.LocalY)
	}
	if h.Text == NoNode || !h.IsText || h.TextOffset > 5 {
		t.Fatalf("text hit %+v", h)
	}
	// past the end of the line: nearest position, not over the text
	h, _ = p.HitTest(r.X+90, r.Y+9)
	if h.Text == NoNode || h.IsText || h.TextOffset != 5 {
		t.Fatalf("beyond the line %+v", h)
	}
	if _, ok := p.HitTest(-1, 0); ok {
		t.Fatal("outside the viewport reported a hit")
	}
}

func TestViewportClamps(t *testing.T) {
	p := NewPage(Options{Width: math.Inf(1), Height: 1e12, DevicePixelRatio: math.Inf(1)})
	if w, h := p.Viewport(); w != MaxViewportSize || h != MaxViewportSize || p.DevicePixelRatio() != MaxDevicePixelRatio {
		t.Fatalf("NewPage viewport %v x %v dpr %v", w, h, p.DevicePixelRatio())
	}
	p.Resize(math.NaN(), -5, 0)
	if w, h := p.Viewport(); w != MaxViewportSize || h != MaxViewportSize {
		t.Fatalf("invalid sizes must keep the old ones, got %v x %v", w, h)
	}
	p.Resize(0.25, 1e9, 1e9)
	if w, h := p.Viewport(); w != 1 || h != MaxViewportSize || p.DevicePixelRatio() != MaxDevicePixelRatio {
		t.Fatalf("Resize clamps gave %v x %v dpr %v", w, h, p.DevicePixelRatio())
	}
	p.SetViewport(math.Inf(1), 50)
	if w, h := p.Viewport(); w != MaxViewportSize || h != 50 {
		t.Fatalf("SetViewport gave %v x %v", w, h)
	}
	// a hostile resize of a loaded page lays out without trouble
	q := newTestPage(t, `<body><div style="width:50vw;height:50vh">x</div><p>text text text</p>`, 100, 100)
	q.Resize(math.Inf(1), math.Inf(1), math.Inf(1))
	q.Layout()
	q.Resize(1, 1, 1e-300)
	q.Layout()
}

func TestHasListeners(t *testing.T) {
	p := newTestPage(t, `<body><p id=p>x`, 100, 100)
	id := byID(t, p, "p")
	if p.HasListeners(id, "click") {
		t.Fatal("listener on a fresh page")
	}
	l := p.AddEventListener(id, "click", func(*Event) {}, ListenerOptions{})
	if !p.HasListeners(id, "click") || p.HasListeners(id, "keydown") || p.HasListeners(NodeDocument, "click") {
		t.Fatal("HasListeners answers wrong")
	}
	p.RemoveEventListener(l)
	if p.HasListeners(id, "click") {
		t.Fatal("removed listener still counted")
	}
}
