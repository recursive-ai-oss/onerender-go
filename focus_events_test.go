package onerender

import (
	"strings"
	"testing"
)

const focusMoverPage = `<style>body{margin:0}input{display:block;width:60px;height:20px;margin:0}</style>
<input id=a><input id=b><input id=c>`

// focusLog records blur, focus, focusout and focusin at the three inputs as
// "type@id" with the related target's id after "<".
func focusLog(t *testing.T, p *Page, log *[]string) {
	t.Helper()
	for _, typ := range []string{"blur", "focus", "focusout", "focusin"} {
		for _, name := range []string{"a", "b", "c"} {
			id := byID(t, p, name)
			p.AddEventListener(id, typ, func(e *Event) {
				s := e.Type + "@" + nameOf(p, id)
				if e.RelatedTarget != NoNode {
					s += "<" + nameOf(p, e.RelatedTarget)
				}
				*log = append(*log, s)
			}, ListenerOptions{})
		}
	}
}

func focusJoin(log []string) string { return strings.Join(log, " ") }

// When a listener moves focus, the update it interrupts stops: the element
// that was to gain focus gets nothing, and focusout still reaches the element
// that lost it, with no related target when a blur listener moved focus. The
// order is what Chrome fires (UI Events section 5.2.4, HTML Standard focus
// update steps).
func TestFocusListenerMovesFocus(t *testing.T) {
	cases := []struct {
		name, typ, on, want string
		final               string
	}{
		{"blur", "blur", "a", "blur@a<b focus@c focusin@c focusout@a", "c"},
		{"focusout", "focusout", "a", "blur@a<b focusout@a<b focus@c focusin@c", "c"},
		{"focus", "focus", "b", "blur@a<b focusout@a<b focus@b<a blur@b<c focusout@b<c focus@c<b focusin@c<b", "c"},
		{"focusin", "focusin", "b", "blur@a<b focusout@a<b focus@b<a focusin@b<a blur@b<c focusout@b<c focus@c<b focusin@c<b", "c"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newTestPage(t, focusMoverPage, 200, 100)
			a, b, c := byID(t, p, "a"), byID(t, p, "b"), byID(t, p, "c")
			p.Focus(a, FocusOptions{})
			var log []string
			focusLog(t, p, &log)
			on := byID(t, p, tc.on)
			p.AddEventListener(on, tc.typ, func(*Event) { p.Focus(c, FocusOptions{}) }, ListenerOptions{})
			p.Focus(b, FocusOptions{})
			if got := focusJoin(log); got != tc.want {
				t.Fatalf("events\n got %s\nwant %s", got, tc.want)
			}
			if p.Focused() != c {
				t.Fatalf("focus %q, want %s", nameOf(p, p.Focused()), tc.final)
			}
		})
	}
}

// A blur listener that gives the old element focus again leaves it focused;
// a focus listener that blurs its element leaves nothing focused and sends no
// focusin.
func TestFocusListenerRefocusesOrBlurs(t *testing.T) {
	p := newTestPage(t, focusMoverPage, 200, 100)
	a, b := byID(t, p, "a"), byID(t, p, "b")
	p.Focus(a, FocusOptions{})
	var log []string
	focusLog(t, p, &log)
	h := p.AddEventListener(a, "blur", func(*Event) { p.Focus(a, FocusOptions{}) }, ListenerOptions{})
	p.Focus(b, FocusOptions{})
	if got, want := focusJoin(log), "blur@a<b focus@a focusin@a focusout@a"; got != want {
		t.Fatalf("refocus\n got %s\nwant %s", got, want)
	}
	if p.Focused() != a {
		t.Fatalf("focus %q, want a", nameOf(p, p.Focused()))
	}
	p.RemoveEventListener(h)
	log = nil
	p.AddEventListener(b, "focus", func(*Event) { p.Blur() }, ListenerOptions{})
	p.Focus(b, FocusOptions{})
	if got, want := focusJoin(log), "blur@a<b focusout@a<b focus@b<a blur@b focusout@b"; got != want {
		t.Fatalf("blur in focus\n got %s\nwant %s", got, want)
	}
	if p.Focused() != NoNode {
		t.Fatalf("focus %q, want none", nameOf(p, p.Focused()))
	}
}

// Taking the focused element, or an ancestor, out of the document blurs it
// first: blur and focusout with no related target, while it is still in the
// tree and nothing is focused. Removing anything else leaves focus alone
// (observed in Chrome; the HTML focus fixup steps change focus silently).
func TestRemovingFocusedElementBlursIt(t *testing.T) {
	const src = `<style>body{margin:0}input{display:block;width:60px;height:20px;margin:0}</style>
<div id=w><input id=a><input id=b></div><input id=c>`
	for _, tc := range []struct {
		name, focus, remove, want string
		focusAfter                string
	}{
		{"element", "a", "a", "blur@a/in-tree/none focusout@a/in-tree/none", ""},
		{"ancestor", "b", "w", "blur@b/in-tree/none focusout@b/in-tree/none", ""},
		{"other", "a", "b", "", "a"},
		{"unrelated", "a", "c", "", "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newTestPage(t, src, 200, 100)
			var log []string
			for _, typ := range []string{"blur", "focusout"} {
				for _, name := range []string{"a", "b"} {
					id := byID(t, p, name)
					p.AddEventListener(id, typ, func(e *Event) {
						st := "in-tree"
						if p.Tree().Parent(id) == NoNode {
							st = "detached"
						}
						f := "none"
						if p.Focused() != NoNode {
							f = nameOf(p, p.Focused())
						}
						if e.RelatedTarget != NoNode {
							f += "<rel"
						}
						log = append(log, e.Type+"@"+nameOf(p, id)+"/"+st+"/"+f)
					}, ListenerOptions{})
				}
			}
			p.Focus(byID(t, p, tc.focus), FocusOptions{})
			doc := p.doc
			ed := doc.Edit()
			if err := ed.Remove(doc.ElementByID(tc.remove)); err != nil {
				t.Fatal(err)
			}
			cs := ed.Commit()
			if _, err := p.Update(cs.New, cs); err != nil {
				t.Fatal(err)
			}
			if got := focusJoin(log); got != tc.want {
				t.Fatalf("events %q, want %q", got, tc.want)
			}
			got := ""
			if p.Focused() != NoNode {
				got = nameOf(p, p.Focused())
			}
			if got != tc.focusAfter {
				t.Fatalf("focus %q, want %q", got, tc.focusAfter)
			}
		})
	}
}
