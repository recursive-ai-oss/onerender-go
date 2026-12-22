package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

// Content inserted before older content has the higher node handle, so these
// documents tell tree order from handle order.

func insertBefore(t *testing.T, p *Page, target, html string) {
	t.Helper()
	ed := p.Document().Edit()
	if err := ed.InsertHTMLBefore(p.DOMNode(byID(t, p, target)), html); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.Layout()
}

func TestTabFromStartingPointInTreeOrder(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}p{margin:0;height:40px}</style><p id=p>text</p><button id=after>after</button>`, 400, 400)
	insertBefore(t, p, "p", `<button id=before>before</button>`)
	for _, c := range []struct {
		shift bool
		want  string
	}{{false, "after"}, {true, "before"}} {
		p.Blur()
		r, _ := p.BoundingClientRect(byID(t, p, "p"))
		in := PointerInput{Action: PointerDown, X: r.X + 5, Y: r.Y + 5}
		p.Pointer(in)
		in.Action = PointerUp
		p.Pointer(in)
		k := KeyInput{Key: "Tab"}
		if c.shift {
			k.Modifiers = ModShift
		}
		p.KeyDown(k)
		if f := p.Focused(); f != byID(t, p, c.want) {
			id, _ := p.Tree().Attr(f, "id")
			t.Errorf("shift %v from the paragraph focused %q, want %q", c.shift, id, c.want)
		}
	}
}

func TestCaretBeyondLineInTreeOrder(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:16px/20px sans-serif}p{margin:0 0 0 50px}</style><p><b id=b>later</b></p>`, 400, 400)
	insertBefore(t, p, "b", `<i id=i>first</i>`)
	text := func(id string) NodeID { return p.Tree().FirstChild(byID(t, p, id)) }
	if c, ok := p.CaretFromPoint(390, 10); !ok || c.Text != text("b") || c.Offset != 5 {
		t.Errorf("past the line: %+v, want the end of the text %d", c, text("b"))
	}
	if c, ok := p.CaretFromPoint(10, 10); !ok || c.Text != text("i") || c.Offset != 0 {
		t.Errorf("before the line: %+v, want the start of the text %d", c, text("i"))
	}
}

func TestStandInScrollMarkerInTreeOrder(t *testing.T) {
	p := newTestPage(t, scrollUIDoc+`<style>#s div.x::scroll-marker{content:none}</style>`, 400, 300)
	p.Frame()
	p.Activate(markerOf(p, "d2", t))
	if !isCurrent(p, t, "d2") {
		t.Fatal("the activated marker is not current")
	}
	insertBefore(t, p, "d2", `<div id=n></div>`)
	ed := p.Document().Edit()
	if err := ed.SetAttribute(p.DOMNode(byID(t, p, "d2")), "class", "x"); err != nil {
		t.Fatal(err)
	}
	var cs *onehtml.ChangeSet = ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.Frame()
	if !isCurrent(p, t, "n") {
		t.Error("the nearest target before the one that lost its marker is not current")
	}
}
