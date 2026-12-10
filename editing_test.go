package onerender

import (
	"strings"
	"testing"
)

const editDoc = `<body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable style="width:300px"><p>Hello world</p><p>Second line</p></div><p id=out>after</p>`

// hostHTML returns the markup inside a host.
func hostHTML(tb testing.TB, p *Page, id string) string {
	tb.Helper()
	return p.DOMNode(byID(tb, p, id)).InnerHTML()
}

func keys(p *Page, ks ...string) {
	for _, k := range ks {
		m := Modifiers(0)
		for {
			switch {
			case strings.HasPrefix(k, "C-"):
				m |= ModControl
				k = k[2:]
				continue
			case strings.HasPrefix(k, "S-"):
				m |= ModShift
				k = k[2:]
				continue
			}
			break
		}
		p.KeyDown(KeyInput{Key: k, Modifiers: m})
		p.KeyUp(KeyInput{Key: k, Modifiers: m})
	}
}

func focusHost(tb testing.TB, p *Page, id string) NodeID {
	tb.Helper()
	h := byID(tb, p, id)
	if !p.Focus(h, FocusOptions{FromKeyboard: true}) {
		tb.Fatal("host did not take focus")
	}
	return h
}

func TestHostTypesAndDeletes(t *testing.T) {
	p := newTestPage(t, editDoc, 400, 300)
	focusHost(t, p, "h")
	if got := p.EditingHost(byID(t, p, "h")); got != byID(t, p, "h") {
		t.Fatalf("host = %v", got)
	}
	keys(p, "X", "y")
	if got, want := hostHTML(t, p, "h"), "<p>XyHello world</p><p>Second line</p>"; got != want {
		t.Fatalf("after typing %q, want %q", got, want)
	}
	keys(p, "Backspace")
	if got, want := hostHTML(t, p, "h"), "<p>XHello world</p><p>Second line</p>"; got != want {
		t.Fatalf("after backspace %q, want %q", got, want)
	}
	keys(p, "ArrowRight", "Delete")
	if got, want := hostHTML(t, p, "h"), "<p>XHllo world</p><p>Second line</p>"; got != want {
		t.Fatalf("after delete %q, want %q", got, want)
	}
}

func TestHostEnterSplitsAndBackspaceJoins(t *testing.T) {
	p := newTestPage(t, editDoc, 400, 300)
	focusHost(t, p, "h")
	keys(p, "ArrowRight", "ArrowRight", "Enter")
	if got, want := hostHTML(t, p, "h"), "<p>He</p><p>llo world</p><p>Second line</p>"; got != want {
		t.Fatalf("after enter %q, want %q", got, want)
	}
	keys(p, "Backspace")
	if got, want := hostHTML(t, p, "h"), "<p>Hello world</p><p>Second line</p>"; got != want {
		t.Fatalf("after backspace %q, want %q", got, want)
	}
	keys(p, "C-z")
	if got, want := hostHTML(t, p, "h"), "<p>He</p><p>llo world</p><p>Second line</p>"; got != want {
		t.Fatalf("after undo %q, want %q", got, want)
	}
	keys(p, "C-y")
	if got, want := hostHTML(t, p, "h"), "<p>Hello world</p><p>Second line</p>"; got != want {
		t.Fatalf("after redo %q, want %q", got, want)
	}
}

func TestHostScenarios(t *testing.T) {
	cases := []struct {
		name, html string
		keys       []string
		want       string
	}{
		{"enter at end", `<div id=h contenteditable><p>ab</p></div>`, []string{"End", "Enter", "x"}, "<p>ab</p><p>x</p>"},
		{"enter at start", `<div id=h contenteditable><p>ab</p></div>`, []string{"Enter"}, "<p><br></p><p>ab</p>"},
		{"empty host types", `<div id=h contenteditable></div>`, []string{"a", "b"}, "ab"},
		{"text in host enter", `<div id=h contenteditable>abcd</div>`, []string{"ArrowRight", "ArrowRight", "Enter"}, "ab<div>cd</div>"},
		{"plain enter", `<div id=h contenteditable=plaintext-only>abcd</div>`, []string{"ArrowRight", "Enter", "x"}, "a\nxbcd"},
		{"shift enter", `<div id=h contenteditable><p>abcd</p></div>`, []string{"ArrowRight", "S-Enter"}, "<p>a<br>bcd</p>"},
		{"backspace joins", `<div id=h contenteditable><p>ab</p><p>cd</p></div>`, []string{"ArrowDown", "Home", "Backspace"}, "<p>abcd</p>"},
		{"delete joins", `<div id=h contenteditable><p>ab</p><p>cd</p></div>`, []string{"End", "Delete"}, "<p>abcd</p>"},
		{"select across", `<div id=h contenteditable><p>abc</p><p>def</p></div>`, []string{"ArrowRight", "S-ArrowDown", "Backspace"}, "<p>aef</p>"},
		{"empty para backspace", `<div id=h contenteditable><p>ab</p><p><br></p></div>`, []string{"ArrowDown", "Backspace"}, "<p>ab</p>"},
		{"delete last char fills", `<div id=h contenteditable><p>a</p></div>`, []string{"ArrowRight", "Backspace"}, "<p><br></p>"},
		{"bold selection", `<div id=h contenteditable><p>abcd</p></div>`, []string{"ArrowRight", "S-ArrowRight", "S-ArrowRight", "C-b"}, "<p>a<b>bc</b>d</p>"},
		{"unbold", `<div id=h contenteditable><p>a<b>bcd</b>e</p></div>`, []string{"ArrowRight", "ArrowRight", "S-ArrowRight", "C-b"}, "<p>a<b>b</b>c<b>d</b>e</p>"},
		{"typing style", `<div id=h contenteditable><p>ab</p></div>`, []string{"ArrowRight", "C-b", "x", "y"}, "<p>a<b>xy</b>b</p>"},
		{"island", `<div id=h contenteditable><p>a<span contenteditable=false>X</span>b</p></div>`, []string{"End", "ArrowLeft", "Backspace"}, "<p>ab</p>"},
		{"spaces", `<div id=h contenteditable><p></p></div>`, []string{"a", " ", " ", "b", " "}, "<p>a&nbsp; b&nbsp;</p>"},
		{"word delete", `<div id=h contenteditable><p>one two three</p></div>`, []string{"C-ArrowRight", "C-ArrowRight", "C-Backspace"}, "<p>one&nbsp; three</p>"},
		{"select all delete", `<div id=h contenteditable><p>a</p><p>b</p></div>`, []string{"C-a", "Delete"}, "<p><br></p>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans">`+tc.html, 400, 300)
			focusHost(t, p, "h")
			keys(p, tc.keys...)
			if got := hostHTML(t, p, "h"); got != tc.want {
				t.Fatalf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestHostEvents(t *testing.T) {
	p := newTestPage(t, editDoc, 400, 300)
	h := focusHost(t, p, "h")
	var log []string
	var ranges []StaticRange
	cancel := false
	for _, typ := range []string{"beforeinput", "input"} {
		typ := typ
		p.AddEventListener(h, typ, func(e *Event) {
			log = append(log, typ+":"+e.InputType+":"+e.Data)
			if typ == "beforeinput" {
				ranges = e.TargetRanges
				if cancel {
					e.PreventDefault()
				}
			}
		}, ListenerOptions{})
	}
	keys(p, "Q")
	if want := "beforeinput:insertText:Q,input:insertText:Q"; strings.Join(log, ",") != want {
		t.Fatalf("events %v, want %s", log, want)
	}
	if len(ranges) != 1 || ranges[0].StartContainer == NoNode {
		t.Fatalf("target ranges %v", ranges)
	}
	log, cancel = nil, true
	keys(p, "W")
	if strings.Join(log, ",") != "beforeinput:insertText:W" {
		t.Fatalf("canceled edit fired %v", log)
	}
	if got := hostHTML(t, p, "h"); !strings.HasPrefix(got, "<p>QHello") {
		t.Fatalf("canceled edit changed the document: %q", got)
	}
}

func TestHostClickPlacesCaretAndTypes(t *testing.T) {
	p := newTestPage(t, editDoc, 400, 300)
	h := byID(t, p, "h")
	r := p.TextRects(textNodeWith(t, p, "Second"))[0]
	p.Pointer(PointerInput{Action: PointerMove, X: r.X + 1, Y: r.Y + 5})
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + 1, Y: r.Y + 5})
	p.Pointer(PointerInput{Action: PointerUp, X: r.X + 1, Y: r.Y + 5})
	if p.Focused() != h {
		t.Fatalf("focus = %v, want host", p.Focused())
	}
	keys(p, "!")
	if got, want := hostHTML(t, p, "h"), "<p>Hello world</p><p>!Second line</p>"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if cr, ok := p.CaretRect(); !ok || cr.W != 1 {
		t.Fatalf("caret %v %v", cr, ok)
	}
}

func TestHostDoubleClickAndDragSelect(t *testing.T) {
	p := newTestPage(t, editDoc, 400, 300)
	r := p.TextRects(textNodeWith(t, p, "Hello"))[0]
	x, y := r.X+3, r.Y+r.H/2
	p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y, ClickCount: 2})
	p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y, ClickCount: 2})
	if got := p.SelectedText(); got != "Hello" {
		t.Fatalf("double click selected %q", got)
	}
	p.Advance(2000)
	r2 := p.TextRects(textNodeWith(t, p, "Second"))[0]
	dragSelect(p, r.X+1, r.Y+5, r2.X+r2.W-1, r2.Y+5)
	if got, want := p.SelectedText(), "Hello world\n\nSecond line"; got != want {
		t.Fatalf("drag selected %q, want %q", got, want)
	}
	if len(p.SelectionRects()) != 2 {
		t.Fatalf("rects %d", len(p.SelectionRects()))
	}
	keys(p, "z")
	if got, want := hostHTML(t, p, "h"), "<p>z</p>"; got != want {
		t.Fatalf("typing over a selection: %q, want %q", got, want)
	}
}

func TestHostPasteAndCut(t *testing.T) {
	p := newTestPage(t, editDoc, 400, 300)
	focusHost(t, p, "h")
	p.SetClipboard(&memClipboard{s: "one\ntwo"})
	if !p.Paste() {
		t.Fatal("paste refused")
	}
	if got, want := hostHTML(t, p, "h"), "<p>one</p><p>twoHello world</p><p>Second line</p>"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	keys(p, "S-ArrowRight", "S-ArrowRight")
	if !p.Cut() {
		t.Fatal("cut refused")
	}
	if got := p.in().clip.ReadText(); got != "He" {
		t.Fatalf("clipboard %q", got)
	}
	if !p.Undo() || !p.Redo() {
		t.Fatal("history")
	}
}

func TestHostComposition(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable><p>ab</p></div>`, 400, 300)
	h := focusHost(t, p, "h")
	var log []string
	for _, typ := range []string{"compositionstart", "compositionupdate", "compositionend", "input"} {
		typ := typ
		p.AddEventListener(h, typ, func(e *Event) { log = append(log, typ+":"+e.Data) }, ListenerOptions{})
	}
	keys(p, "ArrowRight")
	p.CompositionUpdate("ni", 2)
	if !p.Composing() {
		t.Fatal("not composing")
	}
	p.CompositionUpdate("\u4f60", 1)
	if got, want := hostHTML(t, p, "h"), "<p>a\u4f60b</p>"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if _, ok := p.CompositionRect(); !ok {
		t.Fatal("no composition rect")
	}
	p.CompositionCommit("\u4f60")
	if p.Composing() {
		t.Fatal("still composing")
	}
	if got, want := hostHTML(t, p, "h"), "<p>a\u4f60b</p>"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	want := "compositionstart:,compositionupdate:ni,input:ni,compositionupdate:\u4f60,input:\u4f60,compositionupdate:\u4f60,input:\u4f60,compositionend:\u4f60"
	if strings.Join(log, ",") != want {
		t.Fatalf("events\n got %v\nwant %s", log, want)
	}
	keys(p, "C-z")
	if got, want := hostHTML(t, p, "h"), "<p>ab</p>"; got != want {
		t.Fatalf("undo of a composition: %q want %q", got, want)
	}
}

func TestEditableInheritanceAndIslands(t *testing.T) {
	p := newTestPage(t, `<body><div id=a contenteditable><p id=b>x<span id=c contenteditable=false>y<b id=d contenteditable=true>z</b></span></p></div><div id=e contenteditable=plaintext-only>q</div><div id=f contenteditable=bogus>w</div>`, 400, 300)
	for id, want := range map[string]string{"a": "a", "b": "a", "c": "", "d": "d", "e": "e", "f": ""} {
		w := NoNode
		if want != "" {
			w = byID(t, p, want)
		}
		if got := p.EditingHost(byID(t, p, id)); got != w {
			t.Errorf("EditingHost(%s) = %v, want %v", id, got, w)
		}
	}
}

func TestHostDebug(t *testing.T) {
	p := newTestPage(t, editDoc, 400, 300)
	h := focusHost(t, p, "h")
	keys(p, "C-a")
	a, f := p.hostSel(h)
	c, _ := p.newEC(h, p.hostEdit())
	da, _ := p.domPoint(a)
	df, _ := p.domPoint(f)
	t.Logf("dom %v %v", da, df)
	pt := c.deleteRange(da, df)
	t.Logf("after delete %v err=%v: %s", pt, c.err, c.nd(c.host).InnerHTML())
	pt = c.insertText(pt, "z", typingFmt{})
	t.Logf("after insert %v err=%v: %s", pt, c.err, c.nd(c.host).InnerHTML())
}

// A press in a host with nothing to point at puts the caret at the start of
// the host; a selection over text fills the line box and draws the selected
// glyphs in white, or in the colours of a ::selection rule.
func TestHostPressAndSelectionPaint(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/20px Liberation Sans"><div id=h contenteditable style="margin:10px;width:100px"><span style="display:inline-block;width:40px;height:16px"></span></div>`, 200, 80)
	p.Pointer(PointerInput{Action: PointerMove, X: 90, Y: 20})
	p.Pointer(PointerInput{Action: PointerDown, X: 90, Y: 20})
	p.Pointer(PointerInput{Action: PointerUp, X: 90, Y: 20})
	if p.sel == nil || p.sel.focus.Node != byID(t, p, "h") {
		t.Fatalf("no caret in a host without text: %+v", p.sel)
	}

	p = newTestPage(t, `<body style="margin:0;font:16px/20px Liberation Sans"><style>#g::selection{color:#006}</style><div id=h contenteditable style="margin:10px;width:150px">hello world</div><div id=g contenteditable style="width:150px">more</div>`, 200, 80)
	focusHost(t, p, "h")
	keys(p, "S-ArrowRight", "S-ArrowRight")
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var fill Rect
	var white bool
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		switch {
		case it.Kind == ItemFillRect && it.ID.Part() == partSelection:
			fill = it.Rect
		case it.Kind == ItemGlyphRun && it.ID.Part() == partSelText:
			white = true
		}
	}
	if fill.H != 20 || fill.X != 10 || fill.W < 10 {
		t.Errorf("selection fill %v, want the 20 px line box from x=10", fill)
	}
	if !white {
		t.Error("the selected glyphs are not drawn again in the selection text colour")
	}
}
