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

// A payload accessor answers nil for an item of another kind, and the first
// adder error is kept until the list is cleared.
func TestDisplayListStickyErrAndKinds(t *testing.T) {
	var l DisplayList
	if err := l.FillRect(1, Rect{0, 0, 4, 4}, SolidPaint(Color{A: 1})); err != nil {
		t.Fatal(err)
	}
	if l.BorderOf(0) != nil || l.RunOf(0) != nil || l.ImageOf(0) != nil || l.TagOf(0) != nil || l.Matrix3D(0) != nil {
		t.Error("an accessor answered for a FillRect item")
	}
	if l.BorderOf(5) != nil || l.BorderOf(-1) != nil {
		t.Error("an index outside the list gave a payload")
	}
	if ids, _, _, _ := l.GlyphsOf(0); ids != nil || len(l.PathOf(0).Verbs) != 0 || l.FilterOf(0) != nil {
		t.Error("a run, path or filter accessor answered for a FillRect item")
	}
	if l.Err() != nil || l.Validate() != nil {
		t.Fatal("Err before any failure")
	}
	e1 := l.FillRect(1, Rect{}, SolidPaint(Color{}))
	e2 := l.FillRect(0, Rect{}, SolidPaint(Color{}))
	if !errors.Is(e1, ErrListID) || !errors.Is(e2, ErrListID) {
		t.Fatalf("errors %v, %v", e1, e2)
	}
	if l.Err() != e1 || l.Validate() != e1 {
		t.Errorf("Err %v, want the first error %v", l.Err(), e1)
	}
	l.Clear()
	if l.Err() != nil {
		t.Error("Clear kept the error")
	}
}

func TestMatrix3DMulApply(t *testing.T) {
	tr := IdentityMatrix3D
	tr[12], tr[13] = 10, 20
	sc := IdentityMatrix3D
	sc[0], sc[5] = 2, 3
	// sc.Mul(tr) applies tr first: (1,1) -> (11,21) -> (22,63)
	x, y, z, w := sc.Mul(tr).Apply(1, 1, 0)
	if x != 22 || y != 63 || z != 0 || w != 1 {
		t.Errorf("sc.Mul(tr).Apply = %v %v %v %v", x, y, z, w)
	}
	m := Matrix{2, 0, 0, 3, 10, 20}
	m3 := Matrix3D{2, 0, 0, 0, 0, 3, 0, 0, 0, 0, 1, 0, 10, 20, 0, 1}
	ax, ay := m.Apply(4, 5)
	bx, by, _, _ := m3.Apply(4, 5, 0)
	if ax != bx || ay != by {
		t.Errorf("Matrix and Matrix3D disagree: %v,%v and %v,%v", ax, ay, bx, by)
	}
}

func TestIterators(t *testing.T) {
	var l DisplayList
	for i := ItemID(1); i <= 3; i++ {
		l.FillRect(i, Rect{0, 0, 1, 1}, SolidPaint(Color{A: 1}))
	}
	n := 0
	for i, it := range l.All() {
		if i != n || it != &l.Items()[n] {
			t.Fatalf("All yielded %d, %p at %d", i, it, n)
		}
		n++
		if n == 2 {
			break
		}
	}
	if n != 2 {
		t.Errorf("break did not stop All: %d", n)
	}
	tr := NewPage(Options{Width: 10, Height: 10}).Tree()
	p := tr.NewElement("div", NewStyle())
	var kids []NodeID
	for i := 0; i < 3; i++ {
		k := tr.NewElement("span", NewStyle())
		tr.AppendChild(p, k)
		kids = append(kids, k)
	}
	var got []NodeID
	for c := range tr.Children(p) {
		got = append(got, c)
	}
	if len(got) != 3 || got[0] != kids[0] || got[2] != kids[2] {
		t.Errorf("Children = %v, want %v", got, kids)
	}
	for range tr.Children(NoNode) {
		t.Error("NoNode has children")
	}
}
