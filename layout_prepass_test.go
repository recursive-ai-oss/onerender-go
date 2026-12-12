package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// A focus move or a hover that only recolours, outlines or borders elements
// leaves what controls and generated content are made of as it was, so the
// pass that brings them up to date looks at the restyled elements alone.
func TestRestyleWithoutShapeChangeSkipsFullControlPass(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<style>body{margin:0}li{height:20px}button:focus-visible{outline:2px solid blue}.row:focus-within{background:#eee}.row:hover{border-left:3px solid red}</style><ol>`)
	for i := range 300 {
		fmt.Fprintf(&sb, `<li class=row><button id=b%d>b</button><input id=i%d value=x></li>`, i, i)
	}
	sb.WriteString(`</ol>`)
	p := newTestPage(t, sb.String(), 400, 300)
	a, b := byID(t, p, "b1"), byID(t, p, "b2")
	// The first moves settle the page; later ones are the steady state.
	p.Focus(a, FocusOptions{FromKeyboard: true})
	p.Layout()
	p.Focus(b, FocusOptions{FromKeyboard: true})
	p.Layout()
	full, inc := p.ctlFull, p.ctlIncremental
	for i := range 6 {
		next := a
		if i%2 == 0 {
			next = byID(t, p, fmt.Sprintf("b%d", 3+i))
		}
		p.Focus(next, FocusOptions{FromKeyboard: true})
		p.Layout()
	}
	if p.ctlFull != full {
		t.Errorf("%d full passes over every control after focus moves, want none", p.ctlFull-full)
	}
	if p.ctlIncremental == inc {
		t.Error("focus moves never took the pass over the restyled elements")
	}
}

// Changing the display of a list item does change generated content, so the
// full pass still runs and the marker and counter follow.
func TestRestyleThatChangesGeneratedContentStillRunsFullPass(t *testing.T) {
	p := newTestPage(t, `<style>li{margin:0}.off{display:none}</style><ol><li id=a>a</li><li id=b>b</li><li id=c>c</li></ol>`, 200, 200)
	full := p.ctlFull
	doc := p.doc
	ed := doc.Edit()
	if err := ed.SetAttribute(p.DOMNode(byID(t, p, "a")), "class", "off"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if p.ctlFull == full {
		t.Fatal("hiding a list item did not run the full pass")
	}
}
