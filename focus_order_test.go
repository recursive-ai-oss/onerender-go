package onerender

import (
	"strings"
	"testing"
)

// HTML Standard section 6.6.4 (focus update steps) as browsers run them: the
// old element is no longer the active element while blur and focusout fire
// at it, and the new one already is when focus and focusin fire.
func TestFocusUpdateOrder(t *testing.T) {
	p := newTestPage(t, `<body><input id=a><input id=b>`, 400, 100)
	a, b := byID(t, p, "a"), byID(t, p, "b")
	var log []string
	for _, typ := range []string{"blur", "focusout", "focus", "focusin"} {
		for _, id := range []NodeID{a, b} {
			name := map[NodeID]string{a: "a", b: "b"}[id]
			p.AddEventListener(id, typ, func(e *Event) {
				act := "none"
				if f := p.Focused(); f == a {
					act = "a"
				} else if f == b {
					act = "b"
				}
				log = append(log, typ+":"+name+" active="+act)
			}, ListenerOptions{})
		}
	}
	p.Focus(a, FocusOptions{})
	log = nil
	p.Focus(b, FocusOptions{})
	want := "blur:a active=none,focusout:a active=none,focus:b active=b,focusin:b active=b"
	if got := strings.Join(log, ","); got != want {
		t.Errorf("focus moved with events\n got %s\nwant %s", got, want)
	}
	log = nil
	p.Blur()
	if got, want := strings.Join(log, ","), "blur:b active=none,focusout:b active=none"; got != want {
		t.Errorf("blur\n got %s\nwant %s", got, want)
	}
}

// Input Events 2 section 5.1.2 and observed behaviour: getTargetRanges is
// empty for an input or textarea, whose text no Range can address, and one
// range for an editing host.
func TestTargetRangesOfTextControls(t *testing.T) {
	p := newTestPage(t, `<body><input id=i><textarea id=t></textarea><div id=h contenteditable>x</div>`, 400, 200)
	for _, id := range []string{"i", "t", "h"} {
		n := byID(t, p, id)
		var ev *Event
		p.AddEventListener(n, "beforeinput", func(e *Event) {
			cp := *e
			ev = &cp
		}, ListenerOptions{})
		p.Focus(n, FocusOptions{})
		p.InsertText("q")
		if ev == nil {
			t.Fatalf("%s: no beforeinput", id)
		}
		if want := id == "h"; (len(ev.TargetRanges) == 1) != want || (!want && len(ev.TargetRanges) != 0) {
			t.Errorf("%s: %d target ranges", id, len(ev.TargetRanges))
		}
	}
}
