package onerender

import (
	"strings"
	"testing"
)

// A click on a control inside a label is that control's own: the label does
// not send it on to the control it labels.
func TestLabelDoesNotRetargetInnerControlClicks(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><label id=l><input id=a type=checkbox> text <input id=b type=text style="width:80px"></label>`, 400, 100)
	a, b := byID(t, p, "a"), byID(t, p, "b")
	r, _ := p.BoundingClientRect(b)
	in := PointerInput{X: r.X + 10, Y: r.Y + r.H/2}
	in.Action = PointerDown
	p.Pointer(in)
	in.Action = PointerUp
	p.Pointer(in)
	if p.Focused() != b {
		t.Fatalf("focus is %v, want the clicked field", p.Focused())
	}
	if ch := chk(p, a); ch {
		t.Fatal("the label toggled its checkbox from a click on another control")
	}
	// the label's own text still forwards
	l, _ := p.BoundingClientRect(byID(t, p, "l"))
	in = PointerInput{X: l.X + 35, Y: l.Y + 8, Action: PointerDown}
	p.Pointer(in)
	in.Action = PointerUp
	p.Pointer(in)
	if !chk(p, a) {
		t.Fatal("a click on label text did not reach the control")
	}
}

func TestTextareaPageKeys(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 30; i++ {
		sb.WriteString("line\n")
	}
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><textarea id=t rows=5 cols=20>`+sb.String()+`</textarea>`, 400, 300)
	id := byID(t, p, "t")
	p.Focus(id, FocusOptions{})
	p.SetSelectionRange(id, 0, 0, false)
	p.KeyDown(KeyInput{Key: "PageDown"})
	st, _ := p.State(id)
	lines := strings.Count(st.Value[:st.SelectionStart], "\n")
	if lines < 2 || lines > 6 {
		t.Fatalf("PageDown moved the caret %d lines", lines)
	}
	p.KeyDown(KeyInput{Key: "PageUp"})
	if st, _ = p.State(id); st.SelectionStart != 0 {
		t.Fatalf("PageUp left the caret at %d", st.SelectionStart)
	}
	for i := 0; i < 20; i++ {
		p.KeyDown(KeyInput{Key: "PageDown"})
	}
	if st, _ = p.State(id); st.SelectionStart != len(st.Value) {
		t.Fatalf("repeated PageDown stopped at %d of %d", st.SelectionStart, len(st.Value))
	}
}

func chk(p *Page, id NodeID) bool {
	st, _ := p.State(id)
	return st.Checked
}

var _ = strings.Count

func TestFormResetClearsPickerAndFileState(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><form id=f><input id=d type=date value="2026-03-04"><input id=c type=color value="#112233"><input id=fl type=file multiple><input id=t value="a"><select id=s><option>x<option selected>y</select></form>`, 400, 300)
	d, c, fl, tx := byID(t, p, "d"), byID(t, p, "c"), byID(t, p, "fl"), byID(t, p, "t")
	p.SetValue(d, "2027-01-02")
	p.SetValue(c, "#ffffff")
	p.SetValue(tx, "changed")
	p.SetFiles(fl, []File{{Name: "a.txt"}, {Name: "b.txt"}})
	p.Focus(d, FocusOptions{})
	p.KeyDown(KeyInput{Key: "F4"})
	if st, _ := p.State(d); !st.Open {
		t.Fatal("picker did not open")
	}
	p.resetForm(byID(t, p, "f"))
	if st, _ := p.State(d); st.Value != "2026-03-04" || st.Open {
		t.Fatalf("date after reset: %+v", st)
	}
	if st, _ := p.State(c); st.Value != "#112233" {
		t.Fatalf("colour after reset: %q", st.Value)
	}
	if len(p.Files(fl)) != 0 {
		t.Fatal("files survived the reset")
	}
	if st, _ := p.State(fl); st.Value != "" {
		t.Fatalf("file value %q", st.Value)
	}
	if st, _ := p.State(tx); st.Value != "a" {
		t.Fatalf("text after reset: %q", st.Value)
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	fresh := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><form id=f><input id=d type=date value="2026-03-04"><input id=c type=color value="#112233"><input id=fl type=file multiple><input id=t value="a"><select id=s><option>x<option selected>y</select></form>`, 400, 300)
	p.ClearSelection()
	p.Blur()
	if a, b := dumpList(p), dumpList(fresh); a != b {
		t.Fatalf("page after reset differs from a fresh one\n got %.200s\nwant %.200s", a, b)
	}
}

func TestTextControlCaretFromPoint(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><input id=i value="abcdef" style="width:200px"><textarea id=ta cols=10 rows=3>one
two
three</textarea><div id=d>x</div>`, 400, 300)
	i := byID(t, p, "i")
	r, _ := p.BoundingClientRect(i)
	if off, ok := p.TextControlOffset(i, r.X+r.W-2, r.Y+r.H/2); !ok || off != 6 {
		t.Fatalf("far right of the field: %d %v", off, ok)
	}
	if off, ok := p.TextControlOffset(i, r.X+1, r.Y+r.H/2); !ok || off != 0 {
		t.Fatalf("far left: %d %v", off, ok)
	}
	ta := byID(t, p, "ta")
	rt, _ := p.BoundingClientRect(ta)
	if off, ok := p.TextControlOffset(ta, rt.X+rt.W-4, rt.Y+rt.H-4); !ok || off < 8 {
		t.Fatalf("bottom of the textarea: %d %v", off, ok)
	}
	if _, ok := p.TextControlOffset(byID(t, p, "d"), 1, 1); ok {
		t.Fatal("a div is no text control")
	}
}

func TestNavigationStartPoint(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><input id=a><p id=m>middle</p><input id=b><input id=c>`, 300, 200)
	a, b, c, m := byID(t, p, "a"), byID(t, p, "b"), byID(t, p, "c"), byID(t, p, "m")
	p.SetNavigationStart(m)
	p.KeyDown(KeyInput{Key: "Tab"})
	if p.Focused() != b {
		t.Fatalf("Tab from the starting point went to %v, want %v", p.Focused(), b)
	}
	p.Blur()
	p.SetNavigationStart(m)
	p.KeyDown(KeyInput{Key: "Tab", Modifiers: ModShift})
	if p.Focused() != a {
		t.Fatalf("Shift+Tab went to %v, want %v", p.Focused(), a)
	}
	// a press on a non-focusable element sets the point
	p.Blur()
	r, _ := p.BoundingClientRect(m)
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + 2, Y: r.Y + 2})
	p.Pointer(PointerInput{Action: PointerUp, X: r.X + 2, Y: r.Y + 2})
	p.KeyDown(KeyInput{Key: "Tab"})
	if p.Focused() != b {
		t.Fatalf("Tab after a press went to %v", p.Focused())
	}
	p.KeyDown(KeyInput{Key: "Tab"})
	if p.Focused() != c {
		t.Fatal("the starting point was not cleared by focus")
	}
}

func TestReloadFramesAsksTheResolverAgain(t *testing.T) {
	calls := 0
	ready := false
	p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t), BaseURL: "https://x.test/", Documents: func(a string) (string, bool) {
		calls++
		if !ready {
			return "", false
		}
		return "<body><p id=in>hello</p>", true
	}})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><iframe id=f src="doc.html" width=200 height=100></iframe><iframe id=g src="other.html" width=50 height=50>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	f := byID(t, p, "f")
	if p.FrameDocument(f) != nil {
		t.Fatal("a frame shows a document the host does not have")
	}
	if p.FrameDocument(byID(t, p, "g")) != nil {
		t.Fatal("g shows a document")
	}
	before := calls
	p.Layout()
	if calls != before {
		t.Fatal("the resolver answer was not kept")
	}
	ready = true
	p.ReloadFrames("https://x.test/doc.html#frag")
	p.Layout()
	if p.FrameDocument(f) == nil {
		t.Fatal("the frame did not take the document after a reload")
	}
	if p.FrameDocument(byID(t, p, "g")) != nil {
		t.Fatal("a reload of one address reloaded another frame")
	}
	p.ReloadFrames("")
	p.Layout()
	if p.FrameDocument(byID(t, p, "g")) == nil {
		t.Fatal("reload of all frames missed one")
	}
}

// A host window with no controls of its own lets Shift+Tab take focus out of
// the page, and Tab brings it back to the first element.
func TestShiftTabLeavesPage(t *testing.T) {
	for _, html := range []string{`<button id=a>a</button><button id=b>b</button>`, `<button id=a>a</button>`} {
		p := newTestPage(t, html, 300, 200)
		opts := DefaultInputOptions()
		opts.ShiftTabLeavesPage = true
		p.SetInputOptions(opts)
		a := byID(t, p, "a")
		p.Focus(a, FocusOptions{})
		p.KeyDown(KeyInput{Key: "Tab", Modifiers: ModShift})
		if got := p.Focused(); got != NoNode {
			t.Fatalf("%s: Shift+Tab from the first stop focused %v, want nothing", html, got)
		}
		p.KeyDown(KeyInput{Key: "Tab"})
		if got := p.Focused(); got != a {
			t.Fatalf("%s: Tab back in focused %v, want %v", html, got, a)
		}
	}
}
