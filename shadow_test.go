package onerender

import (
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

func TestShadowSlotted(t *testing.T) {
	p := newTestPage(t, `<!doctype html><div id=host><template shadowrootmode=open><style>#in{width:100px;height:100px;background:red}</style><div id=in></div><slot></slot></template><section id=s style="height:20px"></section></div>`, 400, 300)
	wantRect(t, p, "in", 8, 8, 100, 100)
	wantRect(t, p, "s", 8, 108, 384, 20)
}

func TestFirstLineRelativeUnitsOnInline(t *testing.T) {
	p := newTestPage(t, `<!doctype html><style>body{margin:0}p{font:100px Ahem;margin:0}p::first-line{font-size:10px}span{border-left:solid 1em green}</style><p>A <span id=s>b<br>c</span></p>`, 800, 400)
	r := p.Rects(byID(t, p, "s"))
	if len(r) != 2 {
		t.Fatalf("rects %v", r)
	}
	// The first fragment carries the left border: 1em of the first line's 10px font.
	if got := r[0].W; !near(got, 10+10) {
		t.Errorf("first fragment width %v, want 20 (border 10 + one 10px glyph)", got)
	}
}

const shadowEventDoc = `<!doctype html><div id=host><template shadowrootmode=open><div id=in>x</div><slot id=slot></slot></template><span id=light>y</span></div>`

// dispatchLog dispatches ev at the named element and records, for each
// listener that ran, the node it ran on, the target it saw and the phase.
func dispatchLog(t *testing.T, p *Page, at string, ev *Event) []string {
	t.Helper()
	var log []string
	for _, id := range []string{"host", "in", "slot", "light"} {
		id := id
		n := byID(t, p, id)
		p.AddEventListener(n, ev.Type, func(e *Event) {
			log = append(log, id+"<-"+attrID(p, e.Target)+"/"+e.Phase.String())
		}, ListenerOptions{})
	}
	p.DispatchEvent(byID(t, p, at), ev)
	return log
}

func attrID(p *Page, n NodeID) string {
	v, _ := p.Tree().Attr(n, "id")
	return v
}

func TestShadowEventRetargeting(t *testing.T) {
	p := newTestPage(t, shadowEventDoc, 400, 300)
	got := dispatchLog(t, p, "in", &Event{Type: "click", Bubbles: true, Composed: true})
	want := []string{"in<-in/at-target", "host<-host/at-target"}
	if !equalStrings(got, want) {
		t.Errorf("composed: %v, want %v", got, want)
	}
	p = newTestPage(t, shadowEventDoc, 400, 300)
	got = dispatchLog(t, p, "in", &Event{Type: "click", Bubbles: true})
	if want := []string{"in<-in/at-target"}; !equalStrings(got, want) {
		t.Errorf("not composed: %v, want %v", got, want)
	}
}

func TestShadowEventSlotted(t *testing.T) {
	p := newTestPage(t, shadowEventDoc, 400, 300)
	got := dispatchLog(t, p, "light", &Event{Type: "click", Bubbles: true})
	// A slotted node's event goes through its slot, then the host; the target
	// is in the document tree, so it is not retargeted.
	want := []string{"light<-light/at-target", "slot<-light/bubbling", "host<-light/bubbling"}
	if !equalStrings(got, want) {
		t.Errorf("slotted: %v, want %v", got, want)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestShadowHitTest(t *testing.T) {
	p := newTestPage(t, `<!doctype html><body style="margin:0"><div id=host><template shadowrootmode=open><div id=in style="height:30px"></div><slot></slot></template><b id=lit style="display:block;height:20px">a</b></div>`, 400, 300)
	if got := p.ElementFromPoint(5, 10); got != byID(t, p, "in") {
		t.Errorf("point in shadow content hit %v", got)
	}
	if got := p.ElementFromPoint(5, 40); got != byID(t, p, "lit") {
		t.Errorf("point in slotted content hit %v", got)
	}
}

func TestShadowDocumentUpdateEqualsLoad(t *testing.T) {
	src := `<!doctype html><div id=host><template shadowrootmode=open><style>#in{height:30px}</style><div id=in></div><slot></slot></template><b id=lit style="display:block;height:20px">a</b></div>`
	p := newTestPage(t, src, 400, 300)
	doc := p.doc
	ed := doc.Edit()
	var lit onehtml.Node
	for n := range doc.DocumentElement().Descendants() {
		if n.Is("b") {
			lit = n
		}
	}
	if err := ed.SetAttribute(lit, "style", "display:block;height:50px"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	q := newTestPage(t, strings.Replace(src, "height:20px", "height:50px", 1), 400, 300)
	if a, b := dumpGeometry(p), dumpGeometry(q); a != b {
		t.Errorf("update differs from a fresh load:\n%s\nwant\n%s", a, b)
	}
	wantRect(t, p, "lit", 8, 38, 384, 50)
}
