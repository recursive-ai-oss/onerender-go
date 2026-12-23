package onerender

import (
	"strconv"
	"strings"
	"testing"
)

const textDragHTML = `<!doctype html><body style="margin:0;font:20px/30px Liberation Mono">
<p id=p style="margin:0;height:30px">The quick brown fox</p>
<p id=p2 style="margin:0;height:30px">second <b>bold</b> paragraph</p>
<input id=in value="alpha beta gamma" style="display:block;width:300px;height:30px;font:inherit;border:0;padding:0">
<input id=out style="display:block;width:300px;height:30px;font:inherit;border:0;padding:0">
<div id=ce contenteditable style="height:30px">edit one two three</div>
<div id=ce2 contenteditable style="height:30px">dest </div>
<input id=ro readonly value="read only" style="display:block;width:300px;height:30px;font:inherit;border:0;padding:0">
<input id=pw type=password value="secret" style="display:block;width:300px;height:30px;font:inherit;border:0;padding:0">
<div id=us style="user-select:none;height:30px">no select</div>
<a id=a href="#x" style="display:block;height:30px">link text here</a>
<div id=zone style="height:30px">drop zone</div>`

type textDrag struct {
	t   *testing.T
	p   *Page
	log []string
}

func newTextDrag(t *testing.T) *textDrag {
	d := &textDrag{t: t, p: newTestPage(t, textDragHTML, 400, 400)}
	for _, typ := range []string{"mousedown", "mouseup", "click", "selectstart", "dragstart", "dragenter", "dragover", "dragleave", "drop", "dragend", "beforeinput", "input", "pointercancel"} {
		d.p.AddEventListener(NodeDocument, typ, func(e *Event) {
			s := e.Type + "@" + d.name(e.Target)
			if e.InputType != "" {
				s += ":" + e.InputType
			}
			if e.Type == EventDragEnd {
				s += ":" + e.DataTransfer.DropEffect()
			}
			if len(d.log) == 0 || d.log[len(d.log)-1] != s {
				d.log = append(d.log, s)
			}
		}, ListenerOptions{Capture: true})
	}
	return d
}

func (d *textDrag) name(id NodeID) string {
	t := d.p.Tree()
	for ; id != NoNode && t.valid(id); id = t.Parent(id) {
		if v, ok := t.Attr(id, "id"); ok {
			return v
		}
	}
	return "doc"
}

func (d *textDrag) id(id string) NodeID { return byID(d.t, d.p, id) }

func (d *textDrag) text(id string) NodeID { return d.p.tree.nodes[d.id(id)].first }

// at is a point inside the character at offset off of an element's text.
func (d *textDrag) at(id string, off int) (float64, float64) {
	r := rectOf(d.t, d.p, id)
	return r.X + float64(off)*12 + 3, r.Y + 15
}

func (d *textDrag) selectField(id string, a, b int) {
	n := d.id(id)
	d.p.Focus(n, FocusOptions{})
	d.p.SetSelectionRange(n, a, b, false)
	d.p.Layout()
}

func (d *textDrag) selectText(id string, a, b int) {
	if !d.p.SetSelection(TextPosition{d.text(id), a}, TextPosition{d.text(id), b}) {
		d.t.Fatal("not selectable")
	}
}

func (d *textDrag) send(a PointerAction, id string, off int, mods Modifiers) {
	if a == PointerDown {
		d.p.Advance(d.p.in().now + 1000) // every press is a single click
	}
	x, y := d.at(id, off)
	d.p.Pointer(PointerInput{Action: a, X: x, Y: y, Modifiers: mods})
}

func (d *textDrag) drag(from string, fo int, to string, too int, mods Modifiers) {
	d.send(PointerDown, from, fo, 0)
	d.log = d.log[:0]
	d.send(PointerMove, to, too, mods)
	d.send(PointerMove, to, too, mods)
	d.send(PointerUp, to, too, mods)
}

func (d *textDrag) value(id string) string {
	v, _ := d.p.State(d.id(id))
	return v.Value
}

func (d *textDrag) field(id string) string {
	v, _ := d.p.State(d.id(id))
	return strconv.Itoa(v.SelectionStart) + "-" + strconv.Itoa(v.SelectionEnd)
}

func (d *textDrag) has(entry string) bool {
	for _, s := range d.log {
		if s == entry {
			return true
		}
	}
	return false
}

func (d *textDrag) joined() string { return strings.Join(d.log, " ") }

func TestPressOnSelectedTextKeepsIt(t *testing.T) {
	d := newTextDrag(t)
	d.selectText("p", 4, 15)
	d.send(PointerDown, "p", 7, 0)
	if got := d.p.SelectedText(); got != "quick brown" {
		t.Fatalf("after press %q", got)
	}
	d.send(PointerUp, "p", 7, 0)
	a, f, ok := d.p.Selection()
	if !ok || a != f || a.Offset != 7 {
		t.Fatalf("after release %v %v %v", a, f, ok)
	}
	if !d.has("click@p") {
		t.Fatalf("no click: %s", d.joined())
	}

	d.selectField("in", 6, 10)
	d.send(PointerDown, "in", 7, 0)
	if got := d.field("in"); got != "6-10" {
		t.Fatalf("field after press %s", got)
	}
	d.send(PointerUp, "in", 7, 0)
	if got := d.field("in"); got != "7-7" {
		t.Fatalf("field after release %s", got)
	}
}

func TestShiftPressExtendsSelection(t *testing.T) {
	d := newTextDrag(t)
	d.selectText("p", 4, 15)
	d.send(PointerDown, "p", 7, ModShift)
	if got := d.p.SelectedText(); got != "qui" {
		t.Fatalf("selected %q", got)
	}
	d.send(PointerMove, "p", 19, ModShift)
	if d.p.IsExternalDrag() {
		t.Fatal("shift drag started a drag")
	}
}

func TestDragSelectedPageText(t *testing.T) {
	d := newTextDrag(t)
	d.selectText("p2", 0, 6)
	d.p.SetSelection(TextPosition{d.text("p"), 4}, TextPosition{d.p.tree.nodes[d.p.tree.nodes[d.text("p2")].next].first, 2})
	var types []string
	var plain, html, allowed string
	var x float64
	d.p.AddEventListener(NodeDocument, EventDragStart, func(e *Event) {
		types, allowed, x = e.DataTransfer.Types(), e.DataTransfer.EffectAllowed(), e.ClientX
		plain, html = e.DataTransfer.Data("text/plain"), e.DataTransfer.Data("text/html")
	}, ListenerOptions{})
	px, _ := d.at("p", 7)
	d.send(PointerDown, "p", 7, 0)
	d.send(PointerMove, "zone", 3, 0)
	if !d.p.IsExternalDrag() {
		t.Fatalf("no drag: %s", d.joined())
	}
	if want := "quick brown fox\nsecond bo"; strings.ReplaceAll(plain, "\n\n", "\n") != want {
		t.Errorf("plain %q", plain)
	}
	for _, part := range []string{"quick brown fox", "second ", "<b>bo</b>"} {
		if !strings.Contains(html, part) {
			t.Errorf("html %q lacks %q", html, part)
		}
	}
	if strings.Contains(html, "The") || strings.Contains(html, "bold") || allowed != "uninitialized" || x != px || len(types) != 2 {
		t.Errorf("html %q allowed %q x %v types %v", html, allowed, x, types)
	}
	if !d.has("dragstart@p") || !d.has("pointercancel@p") {
		t.Errorf("events %s", d.joined())
	}
}

func TestMoveTextWithinField(t *testing.T) {
	d := newTextDrag(t)
	d.selectField("in", 6, 11) // "beta "
	d.drag("in", 8, "in", 0, 0)
	if got := d.value("in"); got != "beta alpha gamma" {
		t.Fatalf("value %q (%s)", got, d.joined())
	}
	if got := d.field("in"); got != "0-5" {
		t.Errorf("selection %s", got)
	}
	want := "beforeinput@in:deleteByDrag input@in:deleteByDrag beforeinput@in:insertFromDrop input@in:insertFromDrop"
	if !strings.Contains(d.joined(), want) || !d.has("dragend@in:move") {
		t.Errorf("events %s", d.joined())
	}
	d.p.Undo()
	d.p.Undo()
	if got := d.value("in"); got != "alpha beta gamma" {
		t.Errorf("undone %q", got)
	}
}

func TestCopyTextWithControl(t *testing.T) {
	d := newTextDrag(t)
	d.selectField("in", 6, 10)
	d.drag("in", 8, "in", 16, ModControl)
	if got := d.value("in"); got != "alpha beta gammabeta" || !d.has("dragend@in:copy") || strings.Contains(d.joined(), "deleteByDrag") {
		t.Fatalf("value %q (%s)", got, d.joined())
	}
}

func TestDropInsideDraggedText(t *testing.T) {
	d := newTextDrag(t)
	d.selectField("in", 6, 10)
	d.drag("in", 7, "in", 9, 0)
	if got := d.value("in"); got != "alpha beta gamma" || strings.Contains(d.joined(), "beforeinput") {
		t.Fatalf("value %q (%s)", got, d.joined())
	}
}

func TestMoveTextBetweenFields(t *testing.T) {
	d := newTextDrag(t)
	d.selectField("in", 6, 11)
	d.drag("in", 8, "out", 0, 0)
	if d.value("in") != "alpha gamma" || d.value("out") != "beta " {
		t.Fatalf("in %q out %q (%s)", d.value("in"), d.value("out"), d.joined())
	}
}

func TestDragFromReadOnlyFieldCopies(t *testing.T) {
	d := newTextDrag(t)
	d.selectField("ro", 0, 4)
	d.drag("ro", 2, "out", 0, 0)
	if d.value("ro") != "read only" || d.value("out") != "read" || strings.Contains(d.joined(), "deleteByDrag") {
		t.Fatalf("ro %q out %q (%s)", d.value("ro"), d.value("out"), d.joined())
	}
}

func TestPasswordIsNotDragged(t *testing.T) {
	d := newTextDrag(t)
	var data string
	d.p.AddEventListener(NodeDocument, EventDragStart, func(e *Event) { data = e.DataTransfer.Data("text/plain") }, ListenerOptions{})
	d.selectField("pw", 0, 6)
	d.drag("pw", 2, "out", 0, 0)
	if data != "\u2022\u2022\u2022\u2022\u2022\u2022" || d.value("out") != "" || d.p.IsExternalDrag() {
		t.Fatalf("out %q (%s)", d.value("out"), d.joined())
	}
}

func TestMoveTextWithinEditingHost(t *testing.T) {
	for _, c := range []struct {
		to   int
		want string
	}{{18, "edit two threeone "}, {0, "one edit two three"}} {
		d := newTextDrag(t)
		d.p.Focus(d.id("ce"), FocusOptions{})
		d.selectText("ce", 5, 9) // "one "
		d.drag("ce", 6, "ce", c.to, 0)
		got := strings.ReplaceAll(d.p.DOMNode(d.id("ce")).InnerHTML(), "&nbsp;", " ")
		if got != c.want || strings.ReplaceAll(d.p.SelectedText(), "\u00a0", " ") != "one " {
			t.Errorf("to %d: %q selected %q (%s)", c.to, got, d.p.SelectedText(), d.joined())
		}
		d.p.Undo()
		d.p.Undo()
		if got := d.p.DOMNode(d.id("ce")).InnerHTML(); got != "edit one two three" {
			t.Errorf("undone %q", got)
		}
	}
}

func TestMoveTextBetweenEditingHosts(t *testing.T) {
	d := newTextDrag(t)
	d.p.Focus(d.id("ce"), FocusOptions{})
	d.selectText("ce", 5, 8)
	d.drag("ce", 6, "ce2", 5, 0)
	a, b := d.p.DOMNode(d.id("ce")).InnerHTML(), d.p.DOMNode(d.id("ce2")).InnerHTML()
	if strings.Contains(a, "one") || !strings.Contains(b, "one") || !d.has("dragend@ce:move") {
		t.Fatalf("%q %q (%s)", a, b, d.joined())
	}
}

func TestCancelledDragStartKeepsSelection(t *testing.T) {
	d := newTextDrag(t)
	d.p.AddEventListener(NodeDocument, EventDragStart, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	d.selectText("p", 4, 15)
	d.send(PointerDown, "p", 7, 0)
	d.send(PointerMove, "p", 17, 0)
	if d.p.IsExternalDrag() || d.p.SelectedText() != "quick brown" {
		t.Fatalf("selected %q (%s)", d.p.SelectedText(), d.joined())
	}
	d.send(PointerUp, "p", 17, 0)
	if a, f, _ := d.p.Selection(); a != f || a.Offset != 17 {
		t.Fatalf("after release %v %v (%s)", a, f, d.joined())
	}
}

func TestEscapeEndsDrag(t *testing.T) {
	d := newTextDrag(t)
	d.selectField("in", 6, 10)
	d.send(PointerDown, "in", 7, 0)
	d.send(PointerMove, "out", 0, 0)
	d.log = d.log[:0]
	d.p.KeyDown(KeyInput{Key: "Escape"})
	d.send(PointerUp, "out", 0, 0)
	if d.p.IsExternalDrag() || d.value("out") != "" || d.value("in") != "alpha beta gamma" || !d.has("dragleave@out") || !d.has("dragend@in:none") || d.has("drop@out") {
		t.Fatalf("in %q out %q (%s)", d.value("in"), d.value("out"), d.joined())
	}
}

func TestSelectedLinkTextDragsText(t *testing.T) {
	d := newTextDrag(t)
	var data string
	d.p.AddEventListener(NodeDocument, EventDragStart, func(e *Event) { data = e.DataTransfer.Data("text/plain") }, ListenerOptions{})
	d.selectText("a", 0, 4)
	d.send(PointerDown, "a", 2, 0)
	d.send(PointerMove, "zone", 3, 0)
	if data != "link" {
		t.Fatalf("data %q (%s)", data, d.joined())
	}
}

func TestUnselectableTextIsNotDragged(t *testing.T) {
	d := newTextDrag(t)
	d.p.selectAllText()
	d.send(PointerDown, "us", 2, 0)
	d.send(PointerMove, "zone", 3, 0)
	if d.p.IsExternalDrag() {
		t.Fatal("dragged")
	}
}

func TestFinishDrag(t *testing.T) {
	// The host takes the drag to the system and reports how it ended.
	d := newTextDrag(t)
	d.selectField("in", 6, 11)
	d.send(PointerDown, "in", 8, 0)
	d.send(PointerMove, "zone", 3, 0)
	d.log = d.log[:0]
	if !d.p.FinishDrag("move") {
		t.Fatal("no drag")
	}
	if d.value("in") != "alpha gamma" || !d.has("input@in:deleteByDrag") || !d.has("dragend@in:move") || d.p.IsExternalDrag() {
		t.Fatalf("in %q (%s)", d.value("in"), d.joined())
	}
	if d.p.FinishDrag("move") {
		t.Fatal("finished twice")
	}
	// A copy deletes nothing.
	d.selectField("in", 0, 5)
	d.send(PointerDown, "in", 2, 0)
	d.send(PointerMove, "zone", 3, 0)
	d.p.FinishDrag("copy")
	if d.value("in") != "alpha gamma" {
		t.Fatalf("in %q", d.value("in"))
	}
	// The system's drop comes back into the page: the text moves once.
	d.selectField("in", 0, 6)
	d.send(PointerDown, "in", 2, 0)
	d.send(PointerMove, "out", 0, 0)
	x, y := d.at("out", 0)
	effect, _ := d.p.DropExternalDrag(PointerInput{X: x, Y: y})
	d.log = d.log[:0]
	if !d.p.FinishDrag(effect) || d.value("in") != "gamma" || d.value("out") != "alpha " || d.joined() != "dragend@in:move" {
		t.Fatalf("effect %q in %q out %q (%s)", effect, d.value("in"), d.value("out"), d.joined())
	}
}

func TestMoveWithinControlIsOneUndoStep(t *testing.T) {
	d := newTextDrag(t)
	d.selectField("in", 6, 11)
	d.drag("in", 8, "in", 0, 0)
	d.p.Undo()
	if d.value("in") != "alpha beta gamma" || d.field("in") != "6-11" {
		t.Fatalf("undone %q %s", d.value("in"), d.field("in"))
	}
	d.p.Redo()
	if d.value("in") != "beta alpha gamma" || d.field("in") != "0-5" {
		t.Fatalf("redone %q %s", d.value("in"), d.field("in"))
	}
}

func TestDraggableElementWinsOverItsSelectedText(t *testing.T) {
	d := newTextDrag(t)
	d.p.Tree().SetAttr(d.id("p"), "draggable", "true")
	d.p.Layout()
	var data int
	d.p.AddEventListener(NodeDocument, EventDragStart, func(e *Event) { data = len(e.DataTransfer.Types()) }, ListenerOptions{})
	d.selectText("p", 4, 15)
	d.send(PointerDown, "p", 7, 0)
	d.send(PointerMove, "zone", 3, 0)
	if !d.p.IsExternalDrag() || data != 0 {
		t.Fatalf("types %d (%s)", data, d.joined())
	}
}

func TestDropTakenByListenerKeepsSource(t *testing.T) {
	d := newTextDrag(t)
	zone := d.id("zone")
	d.p.AddEventListener(zone, EventDragOver, func(e *Event) {
		e.PreventDefault()
		e.DataTransfer.SetDropEffect("move")
	}, ListenerOptions{})
	d.p.AddEventListener(zone, EventDrop, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	d.selectField("in", 6, 10)
	d.drag("in", 8, "zone", 3, 0)
	if d.value("in") != "alpha beta gamma" || !d.has("dragend@in:move") {
		t.Fatalf("in %q (%s)", d.value("in"), d.joined())
	}
}
