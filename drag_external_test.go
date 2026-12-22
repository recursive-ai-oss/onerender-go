package onerender

import (
	"strings"
	"testing"
)

const dragHTML = `<body style="margin:0;font:16px Liberation Sans"><div id=zone style="width:200px;height:50px">zone</div><input id=txt style="width:200px;display:block"><input id=file type=file style="display:block"><div id=ed contenteditable style="width:200px">hello</div>`

func dragLog(t *testing.T, p *Page, ids ...string) *[]string {
	var log []string
	for _, id := range ids {
		n := byID(t, p, id)
		for _, typ := range []string{EventDragEnter, EventDragOver, EventDragLeave, EventDrop} {
			name := id
			p.AddEventListener(n, typ, func(e *Event) {
				s := e.Type + "@" + name
				if e.Type == EventDrop {
					s += "=" + e.DataTransfer.Data("text/plain")
				} else if e.DataTransfer.Data("text/plain") != "" {
					t.Errorf("%s: data readable before drop", e.Type)
				}
				log = append(log, s)
			}, ListenerOptions{})
		}
	}
	return &log
}

func TestExternalDragSequence(t *testing.T) {
	p := newTestPage(t, dragHTML, 400, 300)
	log := dragLog(t, p, "zone")
	zone := byID(t, p, "zone")
	p.AddEventListener(zone, EventDragOver, func(e *Event) {
		e.PreventDefault()
		e.DataTransfer.SetDropEffect("link")
	}, ListenerOptions{})
	p.AddEventListener(zone, EventDragEnter, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	p.AddEventListener(zone, EventDrop, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	dt := NewDataTransfer()
	dt.SetData("text/plain", "dropped")
	if op := p.BeginExternalDrag(dt, PointerInput{X: 10, Y: 10}); op != "copy" {
		t.Fatalf("operation %q", op) // dragenter alone: the default effect
	}
	if !p.IsExternalDrag() || p.DragOperation() != "copy" {
		t.Fatal("drag not in progress")
	}
	if op := p.MoveExternalDrag(PointerInput{X: 20, Y: 12}); op != "link" {
		t.Fatalf("operation after dragover %q", op)
	}
	p.Advance(400)
	eff, ok := p.DropExternalDrag(PointerInput{X: 20, Y: 12})
	if !ok || eff != "link" || p.IsExternalDrag() {
		t.Fatalf("drop %q %v", eff, ok)
	}
	want := "dragenter@zone dragover@zone dragover@zone dragover@zone drop@zone=dropped"
	// begin: enter; move: over; advance: over; drop: update over, then drop
	if got := strings.Join(*log, " "); got != want {
		t.Fatalf("events\n got %s\nwant %s", got, want)
	}
}

func TestExternalDragRefusedByDefault(t *testing.T) {
	p := newTestPage(t, dragHTML, 400, 300)
	dt := NewDataTransfer()
	dt.SetData("text/plain", "x")
	if op := p.BeginExternalDrag(dt, PointerInput{X: 10, Y: 10}); op != "none" {
		t.Fatalf("operation %q", op)
	}
	if eff, ok := p.DropExternalDrag(PointerInput{X: 10, Y: 10}); ok || eff != "none" {
		t.Fatalf("drop %q %v", eff, ok)
	}
}

func TestExternalDragLeaveAndEnterOnChange(t *testing.T) {
	p := newTestPage(t, dragHTML, 400, 300)
	log := dragLog(t, p, "zone", "txt")
	for _, id := range []string{"zone", "txt"} {
		p.AddEventListener(byID(t, p, id), EventDragEnter, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
		p.AddEventListener(byID(t, p, id), EventDragOver, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	}
	dt := NewDataTransfer()
	dt.SetData("text/plain", "x")
	p.BeginExternalDrag(dt, PointerInput{X: 10, Y: 10})
	p.MoveExternalDrag(PointerInput{X: 10, Y: 60})
	p.MoveExternalDrag(PointerInput{Action: PointerLeave})
	if p.DragOperation() != "none" {
		t.Fatal("operation after leaving")
	}
	want := "dragenter@zone dragenter@txt dragleave@zone dragleave@txt"
	if got := strings.Join(*log, " "); got != want {
		t.Fatalf("events\n got %s\nwant %s", got, want)
	}
	p.CancelDrag()
	if p.IsExternalDrag() {
		t.Fatal("still dragging")
	}
}

func TestExternalDropInsertsTextIntoControls(t *testing.T) {
	p := newTestPage(t, dragHTML, 400, 300)
	txt := byID(t, p, "txt")
	dt := NewDataTransfer()
	dt.SetData("text/plain", "abc")
	r, _ := p.BoundingClientRect(txt)
	if op := p.BeginExternalDrag(dt, PointerInput{X: r.X + 5, Y: r.Y + 5}); op != "copy" {
		t.Fatalf("operation %q", op)
	}
	var typ string
	p.AddEventListener(txt, EventBeforeInput, func(e *Event) { typ = e.InputType }, ListenerOptions{})
	if eff, ok := p.DropExternalDrag(PointerInput{X: r.X + 5, Y: r.Y + 5}); !ok || eff != "copy" {
		t.Fatalf("drop %q %v", eff, ok)
	}
	if st, _ := p.State(txt); st.Value != "abc" || typ != "insertFromDrop" {
		t.Fatalf("value %q input type %q", st.Value, typ)
	}
	// an editing host
	ed := byID(t, p, "ed")
	r, _ = p.BoundingClientRect(ed)
	p.BeginExternalDrag(dt, PointerInput{X: r.X + 150, Y: r.Y + 5})
	p.DropExternalDrag(PointerInput{X: r.X + 150, Y: r.Y + 5})
	if h := p.DOMNode(ed).InnerHTML(); h != "helloabc" {
		t.Fatalf("host html %q", h)
	}
}

func TestExternalDropFilesIntoFileInput(t *testing.T) {
	p := newTestPage(t, dragHTML, 400, 300)
	f := byID(t, p, "file")
	var sawFiles []int
	p.AddEventListener(f, EventDragOver, func(e *Event) { sawFiles = append(sawFiles, len(e.DataTransfer.Files())) }, ListenerOptions{})
	var types []string
	p.AddEventListener(f, EventDragEnter, func(e *Event) { types = e.DataTransfer.Types() }, ListenerOptions{})
	var changes int
	p.AddEventListener(f, EventChange, func(*Event) { changes++ }, ListenerOptions{})
	dt := NewDataTransfer()
	dt.AddFile(File{Name: "a.png", Size: 4})
	dt.AddFile(File{Name: "b.png", Size: 4})
	r, _ := p.BoundingClientRect(f)
	in := PointerInput{X: r.X + 5, Y: r.Y + 5}
	if op := p.BeginExternalDrag(dt, in); op != "copy" {
		t.Fatalf("operation %q", op)
	}
	if _, ok := p.DropExternalDrag(in); !ok {
		t.Fatal("no drop")
	}
	fs := p.Files(f)
	if len(fs) != 1 || fs[0].Name != "a.png" || changes != 1 {
		t.Fatalf("files %v changes %d", fs, changes)
	}
	if len(types) != 1 || types[0] != "Files" || sawFiles[0] != 0 {
		t.Fatalf("protected mode: types %v files %v", types, sawFiles)
	}
}

func TestEffectAllowedRestrictsOperation(t *testing.T) {
	p := newTestPage(t, dragHTML, 400, 300)
	zone := byID(t, p, "zone")
	p.AddEventListener(zone, EventDragOver, func(e *Event) { e.PreventDefault(); e.DataTransfer.SetDropEffect("copy") }, ListenerOptions{})
	p.AddEventListener(zone, EventDragEnter, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	dt := NewDataTransfer()
	dt.SetEffectAllowed("move")
	dt.SetData("text/plain", "x")
	p.BeginExternalDrag(dt, PointerInput{X: 5, Y: 5})
	if op := p.MoveExternalDrag(PointerInput{X: 6, Y: 5}); op != "none" {
		t.Fatalf("copy over a move-only drag gave %q", op)
	}
}

// Dragover goes to the element under the pointer whether or not it took the
// drag; a drag that is canceled or dropped on a refusing element fires nothing
// more, as Chrome's drag controller behaves.
func TestExternalDragTargetsEveryElement(t *testing.T) {
	p := newTestPage(t, dragHTML, 400, 300)
	log := dragLog(t, p, "zone")
	dt := NewDataTransfer()
	dt.SetData("text/plain", "x")
	p.BeginExternalDrag(dt, PointerInput{X: 10, Y: 10})
	p.MoveExternalDrag(PointerInput{X: 12, Y: 10})
	if eff, ok := p.DropExternalDrag(PointerInput{X: 12, Y: 10}); ok || eff != "none" {
		t.Fatalf("drop %q %v", eff, ok)
	}
	want := "dragenter@zone dragover@zone dragover@zone"
	if got := strings.Join(*log, " "); got != want {
		t.Fatalf("events\n got %s\nwant %s", got, want)
	}
	*log = (*log)[:0]
	p.BeginExternalDrag(dt, PointerInput{X: 10, Y: 10})
	p.CancelDrag()
	if got := strings.Join(*log, " "); got != "dragenter@zone" {
		t.Fatalf("after cancel: %s", got)
	}
}

// A drag over a text control shows where the text would land.
func TestDragCaretFollowsPointer(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><input id=i value="abcdefgh" style="width:200px;font:16px sans-serif"><div id=d style="height:40px"></div>`, 300, 100)
	if _, ok := p.DragCaret(); ok {
		t.Fatal("caret without a drag")
	}
	dt := NewDataTransfer()
	dt.SetData("text/plain", "x")
	p.BeginExternalDrag(dt, PointerInput{X: 5, Y: 10})
	p.MoveExternalDrag(PointerInput{X: 5, Y: 10})
	a, ok := p.DragCaret()
	if !ok || a.W != 1 || a.H <= 0 {
		t.Fatalf("caret %v %v", a, ok)
	}
	p.MoveExternalDrag(PointerInput{X: 60, Y: 10})
	b, ok := p.DragCaret()
	if !ok || b.X <= a.X {
		t.Fatalf("caret did not follow: %v then %v", a, b)
	}
	p.MoveExternalDrag(PointerInput{X: 60, Y: 60}) // over the plain div
	if _, ok := p.DragCaret(); ok {
		t.Fatal("caret over a block that takes no text")
	}
	p.CancelDrag()
	if _, ok := p.DragCaret(); ok {
		t.Fatal("caret after the drag")
	}
}
