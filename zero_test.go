package onerender

import (
	"errors"
	"testing"
)

// The zero DisplayList takes items like a new one.
func TestZeroDisplayList(t *testing.T) {
	var l DisplayList
	if err := l.FillRect(1, Rect{0, 0, 10, 10}, SolidPaint(Color{1, 0, 0, 1})); err != nil {
		t.Fatal(err)
	}
	if err := l.FillRect(1, Rect{0, 0, 10, 10}, SolidPaint(Color{1, 0, 0, 1})); err == nil {
		t.Error("a duplicate item ID was accepted")
	}
	if len(l.Items()) != 1 {
		t.Errorf("%d items, want 1", len(l.Items()))
	}
	l.Clear()
	if len(l.Items()) != 0 {
		t.Error("Clear left items")
	}
}

// Geometry and hit queries lay a dirty page out first.
func TestQueriesLayOutLazily(t *testing.T) {
	p := dirtyTestPage(t, `<div id="a" style="width:100px;height:40px"></div>`)
	if n := p.LayoutCount(); n != 0 {
		t.Fatalf("LayoutCount %d before any query", n)
	}
	id := p.ElementFromPoint(5, 5)
	if id == NoNode || p.LayoutCount() != 1 {
		t.Fatalf("ElementFromPoint %v, layouts %d", id, p.LayoutCount())
	}
	p2 := dirtyTestPage(t, `<div id="a" style="width:100px;height:40px"></div>`)
	if r := p2.Rects(p2.Tree().FirstChild(p2.Tree().Root())); p2.LayoutCount() != 1 {
		t.Errorf("Rects %v, layouts %d", r, p2.LayoutCount())
	}
	p3 := dirtyTestPage(t, `<p>x</p>`)
	if p3.Root() == nil {
		t.Error("Root is nil after an implicit layout")
	}
}

// A page a Builder drives refuses the other routes.
func TestBuilderPageIsOwned(t *testing.T) {
	b := NewBuilder(Options{Width: 100, Height: 100})
	if _, err := b.Page().Update(nil, nil); !errors.Is(err, ErrOwned) {
		t.Errorf("Update: %v", err)
	}
	if err := b.Page().LoadDocument(nil); !errors.Is(err, ErrOwned) {
		t.Errorf("LoadDocument: %v", err)
	}
	root, _ := b.AddElement(BuildNode{}, "div")
	_ = root
	if _, err := b.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := b.Page().LoadDocument(nil); !errors.Is(err, ErrOwned) {
		t.Errorf("LoadDocument after Flush: %v", err)
	}
}

// dirtyTestPage loads src and does not lay it out.
func dirtyTestPage(t *testing.T, src string) *Page {
	t.Helper()
	p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	return p
}
