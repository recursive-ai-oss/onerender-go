package onerender

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// imageLog records the load and error events of a page, with what a script
// reads from the element at that moment.
func imageLog(t *testing.T, p *Page, log *[]string) {
	p.SetEventObserver(func(e *Event) {
		if e.Type != EventLoad && e.Type != EventError || e.Target == NodeDocument {
			return
		}
		if e.Bubbles || e.Cancelable || e.Composed {
			t.Errorf("%s: bubbles %v, cancelable %v, composed %v", e.Type, e.Bubbles, e.Cancelable, e.Composed)
		}
		id, _ := p.Tree().Attr(e.Target, "id")
		s := e.Type + " " + id
		if st, ok := p.ImageState(e.Target); ok {
			s += fmt.Sprintf(" %v %dx%d", st.Complete, st.NaturalWidth, st.NaturalHeight)
		}
		*log = append(*log, s)
	})
}

type imageHost struct {
	png  []byte
	late map[string]bool
}

// options serves a picture for names starting "ok" or "hold", bytes that are
// none for "junk", and nothing for the rest; "hold" names are late until
// released.
func (h *imageHost) options(t *testing.T) Options {
	return Options{
		Width: 600, Height: 400, Fonts: loadTestFonts(t), BaseURL: "http://kit.invalid/",
		Resources: func(u string) ([]byte, bool) {
			name := strings.TrimPrefix(u, "http://kit.invalid/")
			switch {
			case h.late[name]:
			case strings.HasPrefix(name, "ok") || strings.HasPrefix(name, "hold"):
				return h.png, true
			case name == "junk.png":
				return []byte("not a picture"), true
			}
			return nil, false
		},
		Pending: func(u string) bool { return h.late[strings.TrimPrefix(u, "http://kit.invalid/")] },
	}
}

func (h *imageHost) page(t *testing.T, html string) (*Page, *[]string) {
	t.Helper()
	if h.png == nil {
		h.png = testPicture(t, 40, 30)
	}
	p := NewPage(h.options(t))
	if err := p.LoadDocument(parseHTML(t, html)); err != nil {
		t.Fatal(err)
	}
	log := &[]string{}
	// Added after the load: nothing has fired yet.
	imageLog(t, p, log)
	return p, log
}

func (h *imageHost) release(p *Page, name string) {
	delete(h.late, name)
	p.ResourceArrived(name)
}

func wantLog(t *testing.T, step string, p *Page, log *[]string, want ...string) {
	t.Helper()
	p.Frame()
	if !slices.Equal(*log, want) {
		t.Errorf("%s:\ngot  %q\nwant %q", step, *log, want)
	}
	*log = nil
}

// The order and coverage Chrome 156 shows.
func TestImageEventsOfALoad(t *testing.T) {
	h := &imageHost{}
	okData := "data:image/png;base64," + base64.StdEncoding.EncodeToString(testPicture(t, 40, 30))
	p, log := h.page(t, `<div><img id=h-ok src=ok1.png><img id=h-junk src=junk.png><div><img id=h-fail src=fail.png></div>
<img id=d-ok src="`+okData+`"><img id=d-bad src="data:image/png;base64,AAAA"><img id=empty src=""><img id=nosrc><img id=nosrc-alt alt=x>
<img id=same src=ok1.png><input type=image id=in-ok src=ok2.png><input type=image id=in-bad src=fail2.png><input type=image id=in-empty src="">
<input id=text><img id=ss-empty srcset=""><img id=ws src="  "><img id=set srcset="`+okData+` 1x"><picture><source srcset=ok6.png><img id=pic src=fail6.png></picture>
<img id=none style="display:none" src=ok7.png></div>`)
	if len(*log) != 0 {
		t.Fatalf("fired inside the load: %q", *log)
	}
	wantLog(t, "first frame", p, log,
		"load d-ok true 40x30", "error d-bad true 0x0", "error empty true 0x0", "error in-empty", "error ws true 0x0", "load set true 40x30",
		"load h-ok true 40x30", "error h-junk true 0x0", "error h-fail true 0x0", "load same true 40x30", "load in-ok", "error in-bad",
		"load pic true 40x30", "load none true 40x30")
	wantLog(t, "second frame", p, log)
	for id, want := range map[string]ImageState{
		"h-ok":   {true, 40, 30, "http://kit.invalid/ok1.png"},
		"h-fail": {true, 0, 0, "http://kit.invalid/fail.png"},
		"empty":  {Complete: true},
		"ws":     {Complete: true},
		"nosrc":  {Complete: true},
		"pic":    {true, 40, 30, "http://kit.invalid/ok6.png"},
	} {
		if got, ok := p.ImageState(byID(t, p, id)); !ok || got != want {
			t.Errorf("%s: %+v %v, want %+v", id, got, ok, want)
		}
	}
	if _, ok := p.ImageState(byID(t, p, "in-ok")); ok {
		t.Error("an input has an image state")
	}
}

// The window hears an image's error in the capture phase and never its load,
// only its own.
func TestImageLoadStopsAtTheDocument(t *testing.T) {
	h := &imageHost{}
	p, _ := h.page(t, `<img id=a src=ok1.png><img id=b src=gone.png>`)
	var got []string
	for _, target := range []NodeID{NodeWindow, NodeDocument} {
		for _, typ := range []string{EventLoad, EventError} {
			p.AddEventListener(target, typ, func(e *Event) {
				got = append(got, fmt.Sprintf("%d %s %d", target, e.Type, len(e.Path)))
			}, ListenerOptions{Capture: true})
		}
	}
	p.Frame()
	want := []string{
		fmt.Sprintf("%d load 4", NodeDocument),
		fmt.Sprintf("%d error 5", NodeWindow), fmt.Sprintf("%d error 5", NodeDocument),
		// The window's own load, whose path is the window alone.
		fmt.Sprintf("%d load 1", NodeWindow),
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Late answers and source changes, as Chrome 156 reports them.
func TestImageEventsOfLateAnswers(t *testing.T) {
	h := &imageHost{late: map[string]bool{"hold1.png": true, "hold2.png": true, "hold3.png": true, "hold5.png": true, "hold6.png": true}}
	p, log := h.page(t, `<div id=box><img id=x1 src=hold1.png><img id=x2 src=hold2.png><img id=x3 src=hold3.png><img id=x4 src=hold1.png></div>`)
	tree := p.Tree()
	x1, x2, x3, x4 := byID(t, p, "x1"), byID(t, p, "x2"), byID(t, p, "x3"), byID(t, p, "x4")
	wantLog(t, "waiting", p, log)
	if s, _ := p.ImageState(x1); s != (ImageState{}) {
		t.Errorf("waiting: %+v", s)
	}
	h.release(p, "hold3.png")
	wantLog(t, "third", p, log, "load x3 true 40x30")
	h.release(p, "hold1.png")
	wantLog(t, "first", p, log, "load x1 true 40x30", "load x4 true 40x30")
	tree.SetAttr(x2, "src", "hold5.png")
	wantLog(t, "changed before the answer", p, log)
	h.release(p, "hold2.png")
	wantLog(t, "the old address answers", p, log)
	delete(h.late, "hold5.png")
	h.late["hold5.png"] = false
	p.ResourceArrived("hold5.png")
	wantLog(t, "the new one answers", p, log, "load x2 true 40x30")
	tree.SetAttr(x1, "src", "fail7.png")
	wantLog(t, "to a missing one", p, log, "error x1 true 0x0")
	tree.SetAttr(x1, "src", "")
	wantLog(t, "to empty", p, log, "error x1 true 0x0")
	tree.RemoveAttr(x3, "src")
	wantLog(t, "source removed", p, log)
	tree.SetAttr(x3, "src", "hold3.png")
	wantLog(t, "and back", p, log, "load x3 true 40x30")
	box := byID(t, p, "box")
	tree.Remove(x4)
	tree.AppendChild(box, x4)
	tree.SetAttr(x4, "title", "moved")
	wantLog(t, "moved", p, log)
	// A script's new Image(): it reports before it is in the document.
	n := tree.NewElement("img", nil)
	tree.SetAttr(n, "id", "n")
	tree.SetAttr(n, "src", "ok9.png")
	wantLog(t, "detached", p, log, "load n true 40x30")
	tree.AppendChild(box, n)
	wantLog(t, "attached", p, log)
}

// Answers delivered together fire in document order, and a source that only
// a picture's source element names counts.
func TestImageEventsTogetherAndPicture(t *testing.T) {
	h := &imageHost{late: map[string]bool{"hold1.png": true, "hold2.png": true}}
	p, log := h.page(t, `<div><img id=b src=hold2.png></div><img id=a src=hold1.png><picture><source id=s srcset=ok1.png><img id=p src=ok2.png></picture>`)
	wantLog(t, "picture", p, log, "load p true 40x30")
	h.late = nil
	p.ResourceArrived("")
	wantLog(t, "all", p, log, "load b true 40x30", "load a true 40x30")
	tree := p.Tree()
	tree.SetAttr(byID(t, p, "s"), "srcset", "ok3.png")
	wantLog(t, "source element changed", p, log, "load p true 40x30")
	tree.Remove(byID(t, p, "s"))
	wantLog(t, "source element removed", p, log, "load p true 40x30")
}

// An edit of the document does not report a picture again.
func TestImageEventsNotRepeatedByUpdate(t *testing.T) {
	for name, shadow := range map[string]string{"plain": "", "shadow": `<div><template shadowrootmode=open><p>shadow</p></template></div>`} {
		h := &imageHost{png: testPicture(t, 40, 30)}
		doc := parseHTML(t, shadow+`<div id=box><img id=a src=ok1.png><p>x</p><img id=b src=gone.png></div>`)
		if doc.HasShadowRoots() != (name == "shadow") {
			t.Fatal("shadow roots")
		}
		p := NewPage(h.options(t))
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		log := &[]string{}
		imageLog(t, p, log)
		update := func(edit func(ed *onehtml.Editor)) {
			t.Helper()
			ed := doc.Edit()
			edit(ed)
			cs := ed.Commit()
			if _, err := p.Update(cs.New, cs); err != nil {
				t.Fatal(err)
			}
			doc = cs.New
			imageLog(t, p, log)
		}
		// Still queued when the document is edited.
		update(func(ed *onehtml.Editor) { _ = ed.SetAttribute(doc.ElementByID("box"), "class", "y") })
		wantLog(t, name+": queued across an edit", p, log, "load a true 40x30", "error b true 0x0")
		update(func(ed *onehtml.Editor) {
			_ = ed.SetAttribute(doc.ElementByID("a"), "title", "t")
			_ = ed.AppendHTML(doc.ElementByID("box"), "<img id=c src=ok2.png>")
		})
		wantLog(t, name+": one new picture", p, log, "load c true 40x30")
		update(func(ed *onehtml.Editor) { _ = ed.SetAttribute(doc.ElementByID("a"), "src", "ok3.png") })
		wantLog(t, name+": a new source", p, log, "load a true 40x30")
	}
}

// Looking for events costs what changed, not the size of the document.
func TestImageEventsWorkIsBounded(t *testing.T) {
	h := &imageHost{}
	var b strings.Builder
	for i := range 500 {
		fmt.Fprintf(&b, "<div><p id=p%d>row</p><img id=i%d src=ok.png width=4 height=4></div>", i, i)
	}
	p, log := h.page(t, b.String())
	p.Frame()
	if len(*log) != 500 {
		t.Fatalf("%d events", len(*log))
	}
	*log = nil
	checks := func(step string, want int, change func()) {
		t.Helper()
		before := p.imgChecks
		change()
		p.Frame()
		if got := p.imgChecks - before; got != want {
			t.Errorf("%s: looked at %d image elements, want %d", step, got, want)
		}
	}
	checks("nothing", 0, func() {})
	tree := p.Tree()
	checks("text", 0, func() { tree.SetText(tree.FirstChild(byID(t, p, "p7")), "other") })
	checks("one source", 1, func() { tree.SetAttr(byID(t, p, "i7"), "src", "ok2.png") })
	if !slices.Equal(*log, []string{"load i7 true 40x30"}) {
		t.Errorf("log %q", *log)
	}
}

// Events queued for a document that is replaced are not fired, and a new
// pixel ratio that changes the chosen picture reports it.
func TestImageEventsReloadAndRatio(t *testing.T) {
	h := &imageHost{}
	p, log := h.page(t, `<img id=a src=ok1.png>`)
	if err := p.LoadDocument(parseHTML(t, `<img id=a src=ok1.png srcset="ok2.png 2x">`)); err != nil {
		t.Fatal(err)
	}
	imageLog(t, p, log)
	wantLog(t, "one document", p, log, "load a true 40x30")
	p.Resize(600, 400, 2)
	wantLog(t, "ratio 2", p, log, "load a true 20x15")
}

// Writing the source a picture already has reports it again; writing anything
// else does not (Chrome 156).
func TestImageSameSourceAgain(t *testing.T) {
	h := &imageHost{}
	p, log := h.page(t, `<img id=a src="ok.png"><img id=b src="no.png"><input type=image id=i src="ok.png">`+
		`<picture><source id=s srcset="ok2.png" type="image/png" width=4><img id=p src="ok.png"></picture>`)
	wantLog(t, "first frame", p, log, "load a true 40x30", "error b true 0x0", "load i", "load p true 40x30")
	tr := p.Tree()
	id := func(s string) NodeID { return byID(t, p, s) }
	set := func(n, name string) {
		v, _ := tr.Attr(id(n), name)
		tr.SetAttr(id(n), name, v)
	}
	set("a", "src")
	set("a", "src")
	wantLog(t, "src twice in a task", p, log, "load a true 40x30")
	tr.SetAttr(id("a"), "alt", "x")
	tr.SetAttr(id("a"), "alt", "x")
	tr.SetAttr(id("a"), "width", "9")
	tr.SetAttr(id("a"), "width", "9")
	wantLog(t, "other attributes", p, log)
	set("b", "src")
	set("i", "src")
	wantLog(t, "broken and input", p, log, "error b true 0x0", "load i")
	for _, name := range []string{"srcset", "type"} {
		set("s", name)
		wantLog(t, "source "+name, p, log, "load p true 40x30")
	}
	set("s", "width")
	wantLog(t, "source width", p, log)

	// An edit of the document that does not write the source reports nothing,
	// and the host says which value it wrote again.
	p2, log2 := h.page(t, `<img id=a src="ok.png">`)
	wantLog(t, "loaded", p2, log2, "load a true 40x30")
	a := byID(t, p2, "a")
	p2.Tree().SetAttr(a, "src", "ok.png")
	wantLog(t, "on a document page", p2, log2, "load a true 40x30")
}
