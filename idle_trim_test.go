package onerender

import (
	"math"
	"testing"
)

// A page unchanged for IdleTrimInterval of host time trims itself; any change, and
// a running animation, keep the trim away.
func TestIdleTrim(t *testing.T) {
	p := newTestPage(t, `<body><div id=a style="width:50px;height:20px;background:red">x</div><input id=i>`, 300, 200)
	if !math.IsInf(p.NextIdleTrimTime(0), 1) {
		t.Fatal("the idle trim is off by default")
	}
	o := DefaultInputOptions()
	o.IdleTrimInterval = 1000
	p.SetInputOptions(o)
	p.Advance(100)
	due := p.NextIdleTrimTime(100)
	if due != 1100 {
		t.Fatalf("due at %v, want 1100", due)
	}
	p.Advance(900)
	if p.idle.trimmed {
		t.Fatal("trimmed before the wait was over")
	}
	// A change restarts the wait.
	p.Focus(byID(t, p, "i"), FocusOptions{})
	p.Advance(900)
	if p.idle.trimmed {
		t.Fatal("trimmed 900 ms after a change")
	}
	p.rootBox.cache2 = &layoutCache{}
	p.Advance(1000)
	if !p.idle.trimmed || p.rootBox.cache2 != nil {
		t.Fatal("an idle page was not trimmed")
	}
	if !math.IsInf(p.NextIdleTrimTime(p.Time()), 1) {
		t.Fatal("a trimmed page has another trim due")
	}
	// The page still lays out and answers after the trim.
	if _, ok := p.BoundingClientRect(byID(t, p, "a")); !ok {
		t.Fatal("no geometry after the trim")
	}
	// A running animation is never idle.
	q := animTestPage(t, animPage)
	qo := DefaultInputOptions()
	qo.IdleTrimInterval = 10
	q.SetInputOptions(qo)
	q.SetTime(0)
	if !q.Animating() {
		t.Fatal("the animation page is not animating")
	}
	for i := 1; i <= 5 && q.Animating(); i++ {
		q.Advance(50)
		if q.idle.trimmed {
			t.Fatal("trimmed under a running animation")
		}
	}
}
