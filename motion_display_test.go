package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// motionEvents records the transition events of a page as "type property@elapsed".
type motionEvents struct{ got []string }

func watchMotion(p *Page) *motionEvents {
	m := &motionEvents{}
	p.SetEventObserver(func(ev *Event) {
		if strings.HasPrefix(ev.Type, "transition") || strings.HasPrefix(ev.Type, "animation") {
			name := ev.PropertyName
			if name == "" {
				name = ev.AnimationName
			}
			m.got = append(m.got, fmt.Sprintf("%s %s @%v", strings.TrimPrefix(ev.Type, "transition"), name, ev.ElapsedTime))
		}
	})
	return m
}

// take returns the events since the last call, joined, and forgets them.
func (m *motionEvents) take() string {
	s := strings.Join(m.got, ", ")
	m.got = nil
	return s
}

const displayFadePage = `<style>.b{width:100px;height:40px;background:#36c;margin:0;display:block;opacity:1;transition:opacity 1s linear,display 1s allow-discrete}
.b.off{display:none;opacity:0}</style><div id=a class=b></div>`

// A box that fades out and leaves with display starts the display transition
// before the opacity one; both are reported (CSS Transitions 2 section 4).
func TestDisplayTransitionEvents(t *testing.T) {
	p := animTestPage(t, displayFadePage)
	m := watchMotion(p)
	motionAt(t, p, "a", "opacity", 0)
	motionSetAttr(t, p, "a", "class", "b off")
	motionAt(t, p, "a", "opacity", 0)
	if got, want := m.take(), "run display @0, start display @0, run opacity @0, start opacity @0"; got != want {
		t.Fatalf("exit: %s, want %s", got, want)
	}
}

// Going back before the exit ends cancels the display transition and starts a
// shorter opacity one from the value reached.
func TestDisplayTransitionInterrupted(t *testing.T) {
	p := animTestPage(t, displayFadePage)
	m := watchMotion(p)
	motionAt(t, p, "a", "opacity", 0)
	motionSetAttr(t, p, "a", "class", "b off")
	motionAt(t, p, "a", "opacity", 0)
	m.take()
	motionAt(t, p, "a", "opacity", 400)
	motionSetAttr(t, p, "a", "class", "b")
	if got := motionAt(t, p, "a", "opacity", 400); got != "0.6" {
		t.Errorf("t=400 opacity = %q, want 0.6", got)
	}
	if got, want := m.take(), "cancel display @0.4, cancel opacity @0.4, run opacity @0, start opacity @0"; got != want {
		t.Errorf("interrupt: %s, want %s", got, want)
	}
	if got := motionAt(t, p, "a", "opacity", 600); got != "0.8" {
		t.Errorf("t=600 opacity = %q, want 0.8", got)
	}
	motionAt(t, p, "a", "opacity", 1000)
	if got, want := m.take(), "end opacity @0.4"; got != want {
		t.Errorf("end: %s, want %s", got, want)
	}
}

// When the exit ends the box goes: what still runs is cancelled where it last
// stood, and the display transition runs and ends at once (observed in
// Chrome).
func TestDisplayTransitionExitEnds(t *testing.T) {
	p := animTestPage(t, displayFadePage)
	m := watchMotion(p)
	motionAt(t, p, "a", "opacity", 0)
	motionSetAttr(t, p, "a", "class", "b off")
	motionAt(t, p, "a", "opacity", 0)
	m.take()
	for _, ms := range []float64{250, 999} {
		motionAt(t, p, "a", "opacity", ms)
	}
	if got := m.take(); got != "" {
		t.Fatalf("before the end: %s", got)
	}
	if got := motionAt(t, p, "a", "display", 1000); got != "none" {
		t.Errorf("t=1000 display = %q, want none", got)
	}
	want := "cancel display @1.0005, cancel opacity @0.999, run display @0, start display @0, end display @1"
	if got := m.take(); got != want {
		t.Errorf("end: %s, want %s", got, want)
	}
}
