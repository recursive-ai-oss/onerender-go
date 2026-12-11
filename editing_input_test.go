package onerender

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

const caseCSS = `<style>body{margin:0;font:16px/20px "Liberation Sans"}.e{margin:10px;width:300px;outline:none}p,ul{margin:0}</style>`

// editPage loads a host page in a 200x80 (or given) viewport.
func hostCasePage(tb testing.TB, body string, w, h float64) *Page {
	tb.Helper()
	return newTestPage(tb, "<!doctype html><html><head><meta charset=\"utf-8\">"+caseCSS+"</head><body>"+body+"</body></html>", w, h)
}

// clickAt presses and releases the primary button at a point.
func hostClickAt(p *Page, x, y float64) {
	p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
	p.Frame()
}

// eventLog records events of the given types on the document.
func hostEventLog(tb testing.TB, p *Page, types ...string) *[]string {
	h := byID(tb, p, "h")
	var log []string
	for _, typ := range types {
		typ := typ
		p.AddEventListener(h, typ, func(e *Event) {
			s := typ
			if e.InputType != "" {
				s += "/" + e.InputType
			}
			if typ == "compositionstart" || typ == "compositionupdate" || typ == "compositionend" || typ == "input" || typ == "beforeinput" {
				if e.DataNull {
					s += ":null"
				} else {
					s += ":" + e.Data
				}
			}
			log = append(log, s)
		}, ListenerOptions{})
	}
	return &log
}

// setAttrDoc sets an attribute through the document and hands the page the
// change set, as a host that owns the document does.
func setAttrDoc(t *testing.T, p *Page, id NodeID, name, value string) {
	t.Helper()
	ed := p.Document().Edit()
	if err := ed.SetAttribute(p.DOMNode(id), name, value); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.Frame()
}

func hostCaretX(t *testing.T, p *Page) float64 {
	t.Helper()
	r, ok := p.CaretRect()
	if !ok {
		t.Fatal("no caret")
	}
	return r.X
}

// A composition ends with the same events as any update of it, and cancelling
// reports an empty string as no data (UI Events composition events; Input
// Events section 5.1).
func TestHostCompositionCommitAndCancelEvents(t *testing.T) {
	p := hostCasePage(t, `<div class=e contenteditable id=h>ab</div>`, 400, 80)
	hostClickAt(p, 210, 20)
	log := hostEventLog(t, p, "compositionstart", "compositionupdate", "compositionend", "beforeinput", "input")
	p.CompositionUpdate("\u306b", 1)
	p.CompositionCommit("\u306b")
	want := "compositionstart:|compositionupdate:に|beforeinput/insertCompositionText:に|input/insertCompositionText:に|" +
		"compositionupdate:に|beforeinput/insertCompositionText:に|input/insertCompositionText:に|compositionend:に"
	if got := strings.Join(*log, "|"); got != want {
		t.Fatalf("commit\n got %s\nwant %s", got, want)
	}

	*log = nil
	p.CompositionUpdate("xyz", 3)
	*log = nil
	p.CompositionCommit("")
	want = "compositionupdate:|beforeinput/insertCompositionText:|input/insertCompositionText:null|compositionend:"
	if got := strings.Join(*log, "|"); got != want {
		t.Fatalf("cancel\n got %s\nwant %s", got, want)
	}
	if got := hostHTML(t, p, "h"); got != "ab\u306b" {
		t.Fatalf("cancel left %q", got)
	}
}

// The composition's first event carries the text it replaces, and the caret
// keys still move inside a composition without ending it.
func TestHostCompositionReplacesSelectionAndKeepsCaretKeys(t *testing.T) {
	p := hostCasePage(t, `<div class=e contenteditable id=h>hello world</div>`, 400, 80)
	hostClickAt(p, 10, 20)
	keys(p, "S-ArrowRight", "S-ArrowRight", "S-ArrowRight", "S-ArrowRight", "S-ArrowRight")
	log := hostEventLog(t, p, "compositionstart")
	p.CompositionUpdate("\u3042", 1)
	if got := strings.Join(*log, "|"); got != "compositionstart:hello" {
		t.Fatalf("start event %q", got)
	}
	if got := hostHTML(t, p, "h"); got != "\u3042 world" {
		t.Fatalf("replaced %q", got)
	}
	p.CompositionCommit("\u3042")

	p = hostCasePage(t, `<div class=e contenteditable id=h>ab</div>`, 400, 80)
	hostClickAt(p, 210, 20)
	p.CompositionUpdate("k", 1)
	x := hostCaretX(t, p)
	keys(p, "ArrowLeft")
	if got := hostCaretX(t, p); got >= x {
		t.Fatalf("caret did not move in the composition: %v then %v", x, got)
	}
	if !p.Composing() {
		t.Fatal("the arrow key ended the composition")
	}
	p.CompositionCommit("k")
	if got := hostCaretX(t, p); got != x {
		t.Fatalf("caret after commit %v, want %v", got, x)
	}
	keys(p, "Backspace")
	if got := hostHTML(t, p, "h"); got != "ab" {
		t.Fatalf("backspace after commit %q", got)
	}
}

// A caret in a left-to-right line with a right-to-left run stands where the
// glyphs are drawn.
func TestHostCaretInRightToLeftRun(t *testing.T) {
	p := hostCasePage(t, `<div class=e contenteditable dir=auto id=h>abc אבג def</div>`, 200, 80)
	hostClickAt(p, 10, 20)
	want := []float64{18.89, 27.8, 35.8, 40.23, 56.58, 47.02}
	for i, w := range want {
		keys(p, "ArrowRight")
		if got := hostCaretX(t, p); math.Abs(got-w) > 0.05 {
			t.Errorf("after %d steps the caret is at %.2f, want %.2f", i+1, got, w)
		}
	}
}

const wrapText = `The quick brown fox jumps over the lazy dog and keeps running far away`

// Home after End at a wrap point goes to the start of the line End was on, and
// the page keys move to the ends of the content when it fits one page.
func TestHostLineAndPageKeys(t *testing.T) {
	p := hostCasePage(t, `<div class=e contenteditable id=h>`+wrapText+`</div>`, 400, 300)
	hostClickAt(p, 70, 20)
	keys(p, "End")
	if r, _ := p.CaretRect(); r.Y != 31 {
		t.Fatalf("End: caret at y=%v, want the start of line 2", r.Y)
	}
	keys(p, "Home")
	if r, _ := p.CaretRect(); r.Y != 11 || r.X != 10 {
		t.Fatalf("Home after End: caret at %v,%v, want the start of line 1", r.X, r.Y)
	}
	hostClickAt(p, 70, 20)
	keys(p, "PageDown")
	if r, _ := p.CaretRect(); r.Y != 31 || math.Abs(r.X-237.7) > 0.05 {
		t.Fatalf("PageDown: caret at %v,%v, want the end of the text", r.X, r.Y)
	}
	keys(p, "PageUp")
	if r, _ := p.CaretRect(); r.Y != 11 || r.X != 10 {
		t.Fatalf("PageUp: caret at %v,%v, want the start of the text", r.X, r.Y)
	}
}

// Moving down passes over a block that is not editable.
func TestHostArrowDownSkipsBlockIsland(t *testing.T) {
	p := hostCasePage(t, `<div class=e contenteditable id=h><p>one</p><p contenteditable="false">fixed</p><p>three</p></div>`, 400, 300)
	hostClickAt(p, 10, 20)
	keys(p, "ArrowDown")
	if r, ok := p.CaretRect(); !ok || r.Y != 51 || r.X != 10 {
		t.Fatalf("caret %v %v, want the start of the third paragraph", r, ok)
	}
	keys(p, "ArrowDown")
	if r, ok := p.CaretRect(); !ok || r.Y != 51 || r.X < 40 {
		t.Fatalf("caret %v %v, want the end of the third paragraph", r, ok)
	}
}

// A host made read-only stops being focused without events, and keys no
// longer edit it, even once it is editable again.
func TestHostReadonlyToggleDropsFocusSilently(t *testing.T) {
	p := hostCasePage(t, `<div class=e contenteditable id=h>hello</div>`, 400, 300)
	h := byID(t, p, "h")
	hostClickAt(p, 210, 20)
	log := hostEventLog(t, p, "blur", "focusout", "focus", "focusin")
	setAttrDoc(t, p, h, "contenteditable", "false")
	if p.Focused() != NoNode || len(*log) != 0 {
		t.Fatalf("focus %v, events %v", p.Focused(), *log)
	}
	setAttrDoc(t, p, h, "contenteditable", "true")
	keys(p, "c")
	if got := hostHTML(t, p, "h"); got != "hello" || p.Focused() != NoNode {
		t.Fatalf("typed into an unfocused host: %q", got)
	}
}

// The caret scrolls into view and no further: a tall host does not jump to its
// top when the selection grows.
func TestHostSelectionScrollsOnlyToCaret(t *testing.T) {
	p := hostCasePage(t, `<div class=e style="width:150px" contenteditable id=h>`+wrapText+`</div>`, 200, 80)
	hostClickAt(p, 30, 20)
	keys(p, "S-ArrowDown", "S-ArrowDown")
	x, y := p.ScrollOffset(p.Tree().Root())
	if x != 0 || y != 0 {
		t.Fatalf("the page scrolled to %v,%v with the caret in view", x, y)
	}
}

// Backspace at the start of a list item reports the start of the item as the
// end of what it removes, as a point of the item, not of its text.
func TestHostListItemBackspaceTargetRange(t *testing.T) {
	p := hostCasePage(t, `<div class=e contenteditable id=h><ul><li id=a>one</li><li id=b>two</li></ul></div>`, 400, 300)
	hostClickAt(p, 10, 30)
	var got []StaticRange
	second := byID(t, p, "b")
	p.AddEventListener(byID(t, p, "h"), "beforeinput", func(e *Event) { got = e.TargetRanges }, ListenerOptions{})
	keys(p, "Backspace")
	if len(got) != 1 || got[0].EndContainer != second || got[0].EndOffset != 0 {
		t.Fatalf("target ranges %+v, want the end at the start of the second item", got)
	}
	if got := hostHTML(t, p, "h"); got != "<ul><li id=\"a\">onetwo</li></ul>" {
		t.Fatalf("joined %q", got)
	}
}

// Typing after a backspace that emptied a bold element is bold again.
func TestHostTypingAfterEmptyingBold(t *testing.T) {
	p := hostCasePage(t, `<div class=e contenteditable id=h>ab<b>c</b>de</div>`, 400, 300)
	hostClickAt(p, 10, 20)
	keys(p, "ArrowRight", "ArrowRight", "ArrowRight", "Backspace", "X")
	if got, want := hostHTML(t, p, "h"), "ab<b>X</b>de"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	// moving the caret drops the pending format
	keys(p, "ArrowRight", "Y")
	if got, want := hostHTML(t, p, "h"), "ab<b>X</b>dYe"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// hostChildCount counts the child nodes of an element in the document.
func hostChildCount(t testing.TB, p *Page, id string) int {
	n := 0
	for c := p.DOMNode(byID(t, p, id)).FirstChild(); c.Valid(); c = c.NextSibling() {
		n++
	}
	return n
}

// Taking bold off and pasting into a bold run leave the text nodes they make
// unjoined, as browsers do; the page still renders as a fresh load would.
func TestHostFormatAndPasteLeaveTextNodesUnjoined(t *testing.T) {
	p := hostCasePage(t, `<div class=e contenteditable id=h>x<b id=b>abc</b>y</div>`, 400, 300)
	hostClickAt(p, 10, 20)
	p.SetClipboard(&memClipboard{s: "NEW"})
	keys(p, "ArrowRight", "ArrowRight", "ArrowRight", "ArrowRight", "C-v")
	if n := hostChildCount(t, p, "b"); n != 2 {
		t.Fatalf("paste at the end of a bold run made %d text nodes in the b element (%q), want 2", n, hostHTML(t, p, "h"))
	}
	p = hostCasePage(t, `<div class=e contenteditable id=h>x<b id=b>abc</b>y</div>`, 400, 300)
	hostClickAt(p, 10, 20)
	keys(p, "ArrowRight", "S-ArrowRight", "S-ArrowRight", "S-ArrowRight", "C-b")
	if got := hostHTML(t, p, "h"); got != "xabcy" {
		t.Fatalf("got %q after taking bold off", got)
	}
	if n := hostChildCount(t, p, "h"); n != 3 {
		t.Fatalf("taking bold off left %d child nodes, want 3 unjoined text nodes", n)
	}
}

var _ = fmt.Sprint
