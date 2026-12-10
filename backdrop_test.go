package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

func backdropPage(t *testing.T, html string) (*Page, *onehtml.Document) {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: 300, Height: 200})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	return p, doc
}

// A modal dialog gets a ::backdrop that fills the viewport, paints under the
// dialog, takes the clicks the dialog does not cover and answers as the
// dialog.
func TestModalBackdropFillsViewportAndHits(t *testing.T) {
	p, doc := backdropPage(t, `<style>
body{margin:0} dialog{margin:0;padding:0;border:0;width:100px;height:40px;background:#36c;top:20px;left:20px}
dialog::backdrop{background:rgb(255,0,0)}</style><p id=x style="margin:0">hello</p><dialog id=d open></dialog>`)
	d := p.NodeOf(doc.ElementByID("d"))
	if got := p.Tree().PseudoNode(d, PseudoBackdrop); got != NoNode {
		t.Fatalf("a non-modal dialog has a backdrop: %v", got)
	}
	if err := p.ShowModal(d); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	b := p.Tree().PseudoNode(d, PseudoBackdrop)
	if b == NoNode {
		t.Fatal("a modal dialog has no backdrop")
	}
	rs := p.Rects(b)
	if len(rs) != 1 || rs[0] != (Rect{0, 0, 300, 200}) {
		t.Fatalf("backdrop box = %v, want the viewport", rs)
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	red, blue := -1, -1
	for i, it := range l.Items() {
		if it.Kind != ItemFillRect {
			continue
		}
		switch {
		case it.Paint.Color == rgb8(255, 0, 0) && it.Rect == (Rect{0, 0, 300, 200}):
			red = i
		case it.Paint.Color == rgb8(0x33, 0x66, 0xcc):
			blue = i
		}
	}
	if red < 0 || blue < 0 || red > blue {
		t.Fatalf("backdrop item %d, dialog item %d: the backdrop must paint first", red, blue)
	}
	if r, ok := p.HitTest(250, 150); !ok || r.Element != d {
		t.Fatalf("a click on the backdrop hit %v, want the dialog %v", r.Element, d)
	}
	if r, ok := p.HitTest(30, 30); !ok || r.Element != d {
		t.Fatalf("a click on the dialog hit %v", r.Element)
	}
	p.CloseModal(d)
	p.Layout()
	if got := p.Tree().PseudoNode(d, PseudoBackdrop); got != NoNode {
		t.Fatal("the backdrop outlived the dialog's time in the top layer")
	}
}

// A popover's backdrop takes no clicks: the user-agent rules give it
// pointer-events: none.
func TestPopoverBackdropIgnoresPointer(t *testing.T) {
	p, doc := backdropPage(t, `<style>body{margin:0} #p{width:50px;height:20px;inset:auto;top:0;left:0;margin:0}
#p::backdrop{background:rgb(0,255,0)}</style><div id=b style="height:200px"></div><div id=p popover></div>`)
	id := p.NodeOf(doc.ElementByID("p"))
	if err := p.ShowPopover(id); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if p.Tree().PseudoNode(id, PseudoBackdrop) == NoNode {
		t.Fatal("a showing popover has no backdrop")
	}
	if r, ok := p.HitTest(250, 150); !ok || r.Element != p.NodeOf(doc.ElementByID("b")) {
		t.Fatalf("a click beside the popover hit %v, want the page", r.Element)
	}
}

// A dialog closing through an overlay transition keeps its backdrop, which
// fades out with it, and loses both when the transition ends.
func TestDialogCloseHoldsOverlayAndBackdrop(t *testing.T) {
	p, doc := backdropPage(t, `<style>dialog{margin:0;padding:0;border:0;width:100px;height:40px;background:#36c;opacity:0;transition:opacity 1s linear,display 1s allow-discrete,overlay 1s allow-discrete}dialog[open]{opacity:1}dialog::backdrop{background:rgba(0,0,0,0);transition:background-color 1s linear,display 1s allow-discrete,overlay 1s allow-discrete}dialog[open]::backdrop{background:rgba(0,0,0,.5)}</style><dialog id=d></dialog>`)
	d := p.NodeOf(doc.ElementByID("d"))
	val := func(pseudo, name string) string {
		p.Layout()
		v, _ := p.ResolvedValue(d, pseudo, name)
		return v
	}
	want := func(at float64, overlay, bg string) {
		t.Helper()
		p.SetTime(at)
		if o, b := val("", "overlay"), val("::backdrop", "background-color"); o != overlay || b != bg {
			t.Errorf("t=%v: overlay %q backdrop %q, want %q %q", at, o, b, overlay, bg)
		}
	}
	p.SetTime(0)
	edit := doc.Edit()
	_ = edit.SetAttribute(doc.ElementByID("d"), "open", "")
	cs := edit.Commit()
	_, _ = p.Update(cs.New, cs)
	doc = cs.New
	_ = p.ShowModal(d)
	want(1000, "auto", "rgba(0, 0, 0, 0.5)")
	p.SetTime(2000)
	edit = doc.Edit()
	_ = edit.RemoveAttribute(doc.ElementByID("d"), "open")
	p.CloseModal(d)
	cs = edit.Commit()
	_, _ = p.Update(cs.New, cs)
	want(2000, "auto", "rgba(0, 0, 0, 0.5)")
	want(2250, "auto", "rgba(0, 0, 0, 0.376)")
	want(3000, "none", "rgba(0, 0, 0, 0)")
	if p.Tree().PseudoNode(d, PseudoBackdrop) != NoNode {
		t.Error("the backdrop outlived the overlay transition")
	}
}
