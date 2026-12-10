package onerender

import (
	"testing"
)

// motionSetAttr edits an attribute of the element with the given id through
// the page's document and applies the change set.
func motionSetAttr(tb testing.TB, p *Page, id, name, value string) {
	tb.Helper()
	doc := p.doc
	el := doc.ElementByID(id)
	if !el.Valid() {
		tb.Fatalf("no element %q", id)
	}
	ed := doc.Edit()
	if err := ed.SetAttribute(el, name, value); err != nil {
		tb.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		tb.Fatal(err)
	}
}

// motionAt moves the clock to ms and returns the computed value of prop.
func motionAt(tb testing.TB, p *Page, id, prop string, ms float64) string {
	tb.Helper()
	p.SetTime(ms)
	p.Layout()
	v, _ := p.ResolvedValue(byID(tb, p, id), "", prop)
	return v
}

// A box leaving with display and opacity transitions stays shown while the
// opacity runs (CSS Transitions 2 section 4).
func TestDisplayExitRunsOpacity(t *testing.T) {
	p := animTestPage(t, `<style>#a{width:50px;height:50px;transition:opacity 1s linear,display 1s linear allow-discrete}
#a.go{opacity:0;display:none}</style><div id=a></div>`)
	motionAt(t, p, "a", "opacity", 0)
	motionSetAttr(t, p, "a", "class", "go")
	for _, c := range []struct {
		ms       float64
		op, disp string
	}{{0, "1", "block"}, {500, "0.5", "block"}, {999, "0.001", "block"}, {1000, "0", "none"}} {
		if got := motionAt(t, p, "a", "opacity", c.ms); got != c.op {
			t.Errorf("t=%v opacity = %q, want %q", c.ms, got, c.op)
		}
		if got := motionAt(t, p, "a", "display", c.ms); got != c.disp {
			t.Errorf("t=%v display = %q, want %q", c.ms, got, c.disp)
		}
	}
}

// A rule inside @starting-style gives the style an element starts from when
// it first renders (CSS Transitions 2 section 3.3).
func TestStartingStyleOnFirstRender(t *testing.T) {
	p := animTestPage(t, `<style>#a{width:50px;height:50px;opacity:1;transition:opacity 1s linear}
@starting-style{#a{opacity:0}}</style><div id=a></div>`)
	for _, c := range []struct {
		ms   float64
		want string
	}{{0, "0"}, {250, "0.25"}, {1000, "1"}} {
		if got := motionAt(t, p, "a", "opacity", c.ms); got != c.want {
			t.Errorf("t=%v opacity = %q, want %q", c.ms, got, c.want)
		}
	}
}

// A box that goes from display: none to shown transitions from its starting
// style, and the display property itself switches at once.
func TestStartingStyleAfterDisplayNone(t *testing.T) {
	p := animTestPage(t, `<style>#a{width:50px;height:50px;transition:opacity 1s linear,display 1s linear allow-discrete}
#a.off{display:none;opacity:0}
@starting-style{#a{opacity:0}}</style><div id=a class=off></div>`)
	motionAt(t, p, "a", "opacity", 0)
	motionSetAttr(t, p, "a", "class", "")
	for _, c := range []struct {
		ms       float64
		op, disp string
	}{{0, "0", "block"}, {500, "0.5", "block"}, {1000, "1", "block"}} {
		if got := motionAt(t, p, "a", "opacity", c.ms); got != c.op {
			t.Errorf("t=%v opacity = %q, want %q", c.ms, got, c.op)
		}
		if got := motionAt(t, p, "a", "display", c.ms); got != c.disp {
			t.Errorf("t=%v display = %q, want %q", c.ms, got, c.disp)
		}
	}
}

func TestUnwrapStartingStyle(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"a{b:c}", "a{b:c}"},
		{"@starting-style{a{b:c}}d{e:f}", " a{b:c} d{e:f}"},
		{"x{@starting-style{b:c}}", "x{ b:c }"},
		{"/*@starting-style{*/a{content:'@starting-style{'}", "/*@starting-style{*/a{content:'@starting-style{'}"},
		{"@STARTING-STYLE { @starting-style { a{b:c} } }", "    a{b:c}    "},
		{"@starting-style{a{b:c}", " a{b:c} "},
	} {
		if got, _ := unwrapStartingStyle(c.in); got != c.want {
			t.Errorf("unwrap(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
