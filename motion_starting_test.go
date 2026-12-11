package onerender

import "testing"

// An element below a display: none ancestor has no box and no before-change
// style: its value is the ordinary one, and it starts from its starting style
// when the ancestor shows (CSS Transitions 2 section 3.3).
func TestStartingStyleBelowHiddenAncestor(t *testing.T) {
	p := animTestPage(t, `<style>.b{width:100px;height:40px;opacity:1;transition:opacity 1s linear}
@starting-style{.b{opacity:0}}.off{display:none}</style><div id=p class=off><div id=c class=b></div></div>`)
	if got := motionAt(t, p, "c", "opacity", 0); got != "1" {
		t.Fatalf("hidden: opacity = %q, want 1", got)
	}
	if got := motionAt(t, p, "c", "opacity", 300); got != "1" {
		t.Fatalf("hidden at 300: opacity = %q, want 1", got)
	}
	motionSetAttr(t, p, "p", "class", "")
	for _, c := range []struct {
		ms   float64
		want string
	}{{300, "0"}, {550, "0.25"}, {1300, "1"}} {
		if got := motionAt(t, p, "c", "opacity", c.ms); got != c.want {
			t.Errorf("shown, t=%v: opacity = %q, want %q", c.ms, got, c.want)
		}
	}
}

// motionInsert appends markup to the element with the given id and applies
// the change set.
func motionInsert(tb testing.TB, p *Page, id, html string) {
	tb.Helper()
	el := p.doc.ElementByID(id)
	if !el.Valid() {
		tb.Fatalf("no element %q", id)
	}
	ed := p.doc.Edit()
	if err := ed.AppendHTML(el, html); err != nil {
		tb.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		tb.Fatal(err)
	}
}

// A descendant that inherits a property from an element that is entering takes
// the value the parent has as its transition runs from the starting style.
func TestStartingStyleInheritedByNewChild(t *testing.T) {
	p := animTestPage(t, `<style>.p{color:#00f;transition:color 1s linear}@starting-style{.p{color:#f00}}
.k{color:inherit}</style><div id=c></div>`)
	motionInsert(t, p, "c", `<div class=p id=q><span class=k id=k>x</span></div>`)
	for _, c := range []struct {
		ms   float64
		want string
	}{{0, "rgb(255, 0, 0)"}, {500, "rgb(128, 0, 128)"}, {1000, "rgb(0, 0, 255)"}} {
		if got := motionAt(t, p, "k", "color", c.ms); got != c.want {
			t.Errorf("t=%v child color = %q, want %q", c.ms, got, c.want)
		}
	}
}

// A registered custom property starts from its starting style like any other
// property, and what reads it follows.
func TestStartingStyleCustomProperty(t *testing.T) {
	p := animTestPage(t, `<style>@property --o{syntax:'<number>';inherits:false;initial-value:1}
.b{--o:1;opacity:var(--o);transition:--o 1s linear}@starting-style{.b{--o:0}}</style><div id=c></div>`)
	motionInsert(t, p, "c", `<div class=b id=q></div>`)
	for _, c := range []struct {
		ms   float64
		want string
	}{{0, "0"}, {250, "0.25"}, {1000, "1"}} {
		if got := motionAt(t, p, "q", "--o", c.ms); got != c.want {
			t.Errorf("t=%v --o = %q, want %q", c.ms, got, c.want)
		}
		if got := motionAt(t, p, "q", "opacity", c.ms); got != c.want {
			t.Errorf("t=%v opacity = %q, want %q", c.ms, got, c.want)
		}
	}
}
