package onerender

import (
	"slices"
	"testing"
)

const detailsDoc = `<!doctype html><style>body{margin:0;font:16px/20px sans-serif}summary{width:300px}</style>
<details id=d><summary id=s><span id=sp>sum</span> <a id=a href=#x>link</a> <input id=c type=checkbox> <label id=l>lab</label></summary>
<summary id=s2>second</summary><div style="height:20px">body</div></details>
<details id=n1 name=n open><summary id=n1s>one</summary></details>
<details id=n2 name=n><summary id=n2s>two</summary></details>
<details id=ds><p style="margin:0;height:40px">body</p></details>`

// detailsPage is a page whose host applies the page's attribute edits, with a
// log of the toggle events.
func detailsPage(t *testing.T) (*Page, *[]string) {
	p := hostEditedPage(t, detailsDoc)
	log := &[]string{}
	for _, name := range []string{"d", "n1", "n2", "ds"} {
		p.AddEventListener(byID(t, p, name), "toggle", func(e *Event) {
			*log = append(*log, name+" "+e.OldState+">"+e.NewState)
		}, ListenerOptions{})
	}
	return p, log
}

func clickOn(t *testing.T, p *Page, id string, touch bool) {
	t.Helper()
	r, ok := p.BoundingClientRect(byID(t, p, id))
	if !ok {
		t.Fatalf("%s has no box", id)
	}
	in := PointerInput{Action: PointerDown, X: r.X + r.W/2, Y: r.Y + r.H/2}
	if touch {
		in.PointerType = PointerTouch
	}
	p.Pointer(in)
	in.Action = PointerUp
	p.Pointer(in)
	p.Frame()
}

func TestSummaryClickTogglesDetails(t *testing.T) {
	p, log := detailsPage(t)
	open := func(id string) bool { return p.hasAttr(byID(t, p, id), "open") }
	for _, step := range []struct {
		id    string
		touch bool
		want  bool
	}{
		{"sp", false, true}, {"sp", false, false}, {"s", true, true}, {"s2", false, true},
		{"a", false, true}, {"c", false, true}, {"l", false, true},
	} {
		clickOn(t, p, step.id, step.touch)
		if open("d") != step.want {
			t.Fatalf("after a click on %s open = %v, want %v", step.id, open("d"), step.want)
		}
	}
	p.Activate(byID(t, p, "d"))
	p.Activate(byID(t, p, "s"))
	p.Frame()
	if open("d") {
		t.Error("click() on the summary did not close")
	}
	want := []string{"d closed>open", "d open>closed", "d closed>open", "d open>closed"}
	if !slices.Equal(*log, want) {
		t.Errorf("toggle events %q, want %q", *log, want)
	}
	// A canceled click does nothing.
	p.AddEventListener(byID(t, p, "s"), "click", func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	clickOn(t, p, "sp", false)
	p.Focus(byID(t, p, "s"), FocusOptions{})
	p.KeyDown(KeyInput{Key: "Enter"})
	p.KeyUp(KeyInput{Key: "Enter"})
	if open("d") {
		t.Error("a canceled click opened the details")
	}
}

func TestSummaryKeys(t *testing.T) {
	p, log := detailsPage(t)
	press := func(k string) {
		p.KeyDown(KeyInput{Key: k})
		p.KeyUp(KeyInput{Key: k})
		p.Frame()
	}
	press("Tab")
	if p.Focused() != byID(t, p, "s") {
		t.Fatal("Tab did not focus the summary")
	}
	press("Enter")
	press(" ")
	press(" ")
	press("Enter")
	press("Tab") // the link: the details is closed, so no second summary
	want := []string{"d closed>open", "d open>closed", "d closed>open", "d open>closed"}
	if !slices.Equal(*log, want) || p.Focused() != byID(t, p, "a") {
		t.Errorf("toggle events %q, focus %v", *log, p.Focused())
	}
	if _, y := p.ScrollOffset(p.Tree().Root()); y != 0 {
		t.Errorf("Space scrolled the page by %v", y)
	}
	if p.Focusable(byID(t, p, "s2")) {
		t.Error("a second summary is focusable")
	}
}

func TestDefaultSummary(t *testing.T) {
	p, log := detailsPage(t)
	d := byID(t, p, "ds")
	r, _ := p.BoundingClientRect(d)
	click := func(y float64) {
		p.Pointer(PointerInput{Action: PointerDown, X: 100, Y: y})
		p.Pointer(PointerInput{Action: PointerUp, X: 100, Y: y})
		p.Frame()
		r, _ = p.BoundingClientRect(d)
	}
	// The label and the room beside it are one summary.
	for x := 5.0; x < 300; x += 7 {
		if e := p.ElementFromPoint(x, r.Y+10); e != d {
			t.Fatalf("x=%v hits %q, want the details element", x, p.tree.Tag(e))
		}
	}
	click(r.Y + 10)
	if !p.hasAttr(d, "open") || p.Focused() != d {
		t.Fatalf("open %v focus %v", p.hasAttr(d, "open"), p.Focused())
	}
	// The open element's own room below the body is not its summary.
	p.Blur()
	click(r.Y + 30)
	p.Activate(d)
	p.Frame()
	if !p.hasAttr(d, "open") {
		t.Error("closed from outside the summary")
	}
	p.Focus(d, FocusOptions{})
	p.KeyDown(KeyInput{Key: "Enter"})
	p.Frame()
	if p.hasAttr(d, "open") {
		t.Error("Enter did not close")
	}
	if want := []string{"ds closed>open", "ds open>closed"}; !slices.Equal(*log, want) {
		t.Errorf("toggle events %q", *log)
	}
}

func TestDetailsNameGroupsAndHostChanges(t *testing.T) {
	p, log := detailsPage(t)
	n1, n2 := byID(t, p, "n1"), byID(t, p, "n2")
	clickOn(t, p, "n2s", false)
	if p.hasAttr(n1, "open") || !p.hasAttr(n2, "open") {
		t.Fatal("opening one of a group left the other open")
	}
	if want := []string{"n2 closed>open", "n1 open>closed"}; !slices.Equal(*log, want) {
		t.Fatalf("toggle events %q, want %q", *log, want)
	}
	// The host changes open itself; the tasks of one element are one.
	*log = nil
	p.editAttr(n1, "open", "", false)
	p.editAttr(n1, "open", "", true)
	p.editAttr(n1, "open", "", false)
	p.Frame()
	if p.hasAttr(n2, "open") {
		t.Error("the host's change left the group with two open")
	}
	if want := []string{"n1 closed>open", "n2 open>closed"}; !slices.Equal(*log, want) {
		t.Errorf("toggle events %q, want %q", *log, want)
	}
}

func TestDetailsNameGroupsOnArrival(t *testing.T) {
	// As a document loads, the first open member of a group stays open.
	p := hostEditedPage(t, `<details id=a name=g open></details><details id=b name=g open></details>
<details id=c name=g></details><details id=o open></details>`)
	open := func(want ...string) {
		t.Helper()
		for _, id := range []string{"a", "b", "c", "o"} {
			if has := p.hasAttr(byID(t, p, id), "open"); has != slices.Contains(want, id) {
				t.Errorf("%s open = %v", id, has)
			}
		}
	}
	var log []string
	for _, id := range []string{"a", "b"} {
		p.AddEventListener(byID(t, p, id), "toggle", func(e *Event) { log = append(log, id+" "+e.NewState) }, ListenerOptions{})
	}
	p.Frame()
	open("a", "o")
	if len(log) != 0 {
		t.Errorf("toggle events at load %q, want none", log)
	}
	// A member that gets its name while open, or is inserted open ahead of the
	// open one, closes itself.
	p.editAttr(byID(t, p, "o"), "name", "g", false)
	p.Frame()
	open("a")
}

func TestDetailsInsertedOpenCloses(t *testing.T) {
	p := NewPage(Options{})
	tr := p.Tree()
	root := tr.NewElement("html", NewStyle())
	tr.SetRoot(root)
	details := func() NodeID {
		id := tr.NewElement("details", NewStyle())
		tr.SetAttr(id, "name", "g")
		tr.SetAttr(id, "open", "")
		return id
	}
	old := details()
	tr.AppendChild(root, old)
	p.Frame()
	// Inside an inserted wrapper, and earlier in the tree than the open one.
	wrap := tr.NewElement("div", NewStyle())
	new1 := details()
	tr.AppendChild(wrap, new1)
	tr.InsertBefore(root, wrap, old)
	p.Frame()
	if !p.hasAttr(old, "open") || p.hasAttr(new1, "open") {
		t.Fatalf("old open = %v, inserted open = %v; want true, false", p.hasAttr(old, "open"), p.hasAttr(new1, "open"))
	}
}
