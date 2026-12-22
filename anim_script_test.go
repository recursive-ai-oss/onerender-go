package onerender

import (
	"errors"
	"math"
	"strconv"
	"testing"
)

const animDoc = `<body style="margin:0"><div id=a style="width:100px;height:20px"></div><div id=b style="width:100px;height:20px"></div>`

func opacityKF(from, to string) []Keyframe {
	return []Keyframe{{Values: map[string]string{"opacity": from}}, {Values: map[string]string{"opacity": to}}}
}

func TestAnimateAppliesAndFinishes(t *testing.T) {
	p := newTestPage(t, animDoc, 400, 300)
	a := byID(t, p, "a")
	var events []string
	p.SetAnimationListener(func(e AnimationEvent) { events = append(events, e.Type) })
	an, err := p.Animate(a, opacityKF("0", "1"), AnimateOptions{AnimationTiming: AnimationTiming{Duration: 1000, Fill: FillForwards}})
	if err != nil {
		t.Fatal(err)
	}
	if st := an.PlayState(); st != PlayStateRunning {
		t.Fatalf("play state %v, want running", st)
	}
	opacity := func() float64 {
		p.Layout()
		return p.tree.Style(a).Opacity
	}
	if o := opacity(); o != 0 {
		t.Errorf("opacity at 0 ms: %v", o)
	}
	p.Advance(250)
	if o := opacity(); math.Abs(o-0.25) > 1e-9 {
		t.Errorf("opacity at 250 ms: %v", o)
	}
	p.Advance(2000)
	if st := an.PlayState(); st != PlayStateFinished {
		t.Errorf("play state %v after the end, want finished", st)
	}
	if o := opacity(); o != 1 {
		t.Errorf("filled opacity %v, want 1", o)
	}
	if ct, ok := an.CurrentTime(); !ok || ct != 1000 {
		t.Errorf("current time %v %v, want 1000", ct, ok)
	}
	if len(events) != 1 || events[0] != "finish" {
		t.Errorf("events %v, want [finish]", events)
	}
	an.Cancel()
	p.Advance(16)
	if o := opacity(); o != 1 {
		t.Errorf("a cancelled animation still applies: opacity %v", o)
	}
	if len(events) != 2 || events[1] != "cancel" {
		t.Errorf("events %v, want [finish cancel]", events)
	}
}

func TestAnimationStateMachine(t *testing.T) {
	p := newTestPage(t, animDoc, 400, 300)
	a := byID(t, p, "a")
	an, _ := p.Animate(a, opacityKF("0", "1"), AnimateOptions{AnimationTiming: AnimationTiming{Duration: 1000, Fill: FillBoth}})
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(an.Pause())
	must(an.SetCurrentTime(250))
	if st, ct := an.PlayState(), func() float64 { v, _ := an.CurrentTime(); return v }(); st != PlayStatePaused || ct != 250 {
		t.Fatalf("paused at %v state %v", ct, st)
	}
	must(an.Reverse())
	if an.PlaybackRate() != -1 || an.PlayState() != PlayStateRunning {
		t.Fatalf("after reverse: rate %v state %v", an.PlaybackRate(), an.PlayState())
	}
	p.Advance(100)
	if ct, _ := an.CurrentTime(); math.Abs(ct-150) > 1e-9 {
		t.Errorf("reversed current time %v after 100 ms, want 150", ct)
	}
	must(an.Finish()) // negative rate finishes at 0
	if ct, _ := an.CurrentTime(); ct != 0 || an.PlayState() != PlayStateFinished {
		t.Errorf("finish at rate -1: time %v state %v", ct, an.PlayState())
	}
	must(an.SetPlaybackRate(0))
	if err := an.Finish(); err == nil {
		t.Error("finish with a playback rate of 0 succeeded")
	} else {
		var ae *AnimationError
		if !errors.As(err, &ae) || ae.Name != "InvalidStateError" {
			t.Errorf("finish error %v", err)
		}
	}
	// An infinite animation cannot finish forwards or play backwards from nothing.
	inf, _ := p.Animate(a, opacityKF("0", "1"), AnimateOptions{AnimationTiming: AnimationTiming{Duration: 100, Iterations: math.Inf(1)}})
	if err := inf.Finish(); err == nil {
		t.Error("infinite animation finished")
	}
	// Invalid timing and keyframes are TypeErrors.
	for name, o := range map[string]AnimateOptions{
		"duration": {AnimationTiming: AnimationTiming{Duration: -1}},
		"easing":   {AnimationTiming: AnimationTiming{Easing: "wobble"}},
		"iters":    {AnimationTiming: AnimationTiming{Iterations: math.NaN()}},
	} {
		if _, err := p.Animate(a, opacityKF("0", "1"), o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := p.Animate(a, []Keyframe{{Offset: 0.8, HasOffset: true}, {Offset: 0.2, HasOffset: true}}, AnimateOptions{}); err == nil {
		t.Error("offsets out of order accepted")
	}
	if _, err := p.Animate(NoNode, opacityKF("0", "1"), AnimateOptions{}); !errors.Is(err, ErrAnimationNoNode) {
		t.Errorf("no node: %v", err)
	}
}

func TestComputedTimingIterationsDirectionAndFill(t *testing.T) {
	p := newTestPage(t, animDoc, 400, 300)
	an, _ := p.Animate(byID(t, p, "a"), opacityKF("0", "1"), AnimateOptions{AnimationTiming: AnimationTiming{
		Duration: 1000, Delay: 100, EndDelay: 50, Iterations: 2, IterationStart: 0.5, Direction: PlaybackAlternate, Fill: FillBoth, Easing: "ease-in"}})
	an.Pause()
	type want struct {
		ct, prog, iter float64
	}
	for _, w := range []want{{0, 0.315, 0}, {600, 1, 1}, {1100, 0.315, 1}, {2150, 0.315, 2}} {
		an.SetCurrentTime(w.ct)
		c := an.ComputedTiming()
		prog, hasProg := c.Progress()
		iter, _ := c.CurrentIteration()
		if c.EndTime != 2150 || c.ActiveDuration != 2000 || !hasProg || math.Abs(prog-w.prog) > 0.001 || iter != w.iter {
			t.Errorf("at %v: %+v progress %v iteration %v, want %v %v", w.ct, c, prog, iter, w.prog, w.iter)
		}
	}
	// No fill: nothing applies before the start.
	nf, _ := p.Animate(byID(t, p, "b"), opacityKF("0", "1"), AnimateOptions{AnimationTiming: AnimationTiming{Duration: 200, Delay: 100}})
	nf.Pause()
	_, hasProg := nf.ComputedTiming().Progress()
	_, hasIter := nf.ComputedTiming().CurrentIteration()
	if c := nf.ComputedTiming(); hasProg || hasIter {
		t.Errorf("before the start without fill: %+v", c)
	}
}

func TestReplacedAnimationsAndPersist(t *testing.T) {
	p := newTestPage(t, animDoc, 400, 300)
	a := byID(t, p, "a")
	var got []string
	p.SetAnimationListener(func(e AnimationEvent) { got = append(got, e.Type+strconv.Itoa(e.Animation.seq)) })
	r1, _ := p.Animate(a, opacityKF("0.2", "0.4"), AnimateOptions{AnimationTiming: AnimationTiming{Duration: 100, Fill: FillForwards}})
	r2, _ := p.Animate(a, opacityKF("0.6", "0.8"), AnimateOptions{AnimationTiming: AnimationTiming{Duration: 100, Fill: FillForwards}})
	p.Advance(400)
	if r1.ReplaceState() != ReplaceRemoved || r2.ReplaceState() != ReplaceActive {
		t.Fatalf("replace states %v %v", r1.ReplaceState(), r2.ReplaceState())
	}
	if l := p.Animations(NoNode, false); len(l) != 1 || l[0] != r2 {
		t.Errorf("listed %d animations, want only the newer", len(l))
	}
	if len(got) != 3 || got[0] != "finish1" || got[1] != "finish2" || got[2] != "remove1" {
		t.Errorf("events %v", got)
	}
	r1.Persist()
	if l := p.Animations(NoNode, false); len(l) != 2 || l[0] != r1 {
		t.Errorf("persisted animation not listed: %d", len(l))
	}
	p.Advance(16)
	if r1.ReplaceState() != ReplacePersisted {
		t.Errorf("persisted animation was replaced again: %v", r1.ReplaceState())
	}
}

func TestAnimationsListCSSOrigin(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><style>#b{width:100px;height:20px;transition:width 3s linear 1s}#b.w{width:150px}</style><div id=a></div><div id=b></div>`, 400, 300)
	a, b := byID(t, p, "a"), byID(t, p, "b")
	s, _ := p.Animate(a, opacityKF("0", "1"), AnimateOptions{AnimationTiming: AnimationTiming{Duration: 3000}})
	p.Advance(100)
	setAttrDoc(t, p, b, "class", "w")
	p.Advance(100)
	l := p.Animations(NoNode, false)
	if len(l) != 2 || l[0].Origin() != AnimationOriginCSSTransition || l[1] != s {
		t.Fatalf("listed %d animations, want the transition then the script animation", len(l))
	}
	tr := l[0]
	if tr.Name() != "width" || tr.PlayState() != PlayStateRunning || tr.Timing().Delay != 1000 || tr.Timing().Duration != 3000 || tr.Timing().Fill != FillBackwards {
		t.Errorf("transition view: %q %v %+v", tr.Name(), tr.PlayState(), tr.Timing())
	}
	if c := tr.ComputedTiming(); c.EndTime != 4000 || c.ActiveDuration != 3000 {
		t.Errorf("transition computed timing %+v", c)
	}
	if kf := tr.Keyframes(); len(kf) != 2 || kf[0].Values["width"] != "100px" || kf[1].Values["width"] != "150px" {
		t.Errorf("transition keyframes %+v", kf)
	}
	if on := p.Animations(a, false); len(on) != 1 || on[0] != s {
		t.Errorf("animations of #a: %d", len(on))
	}
	if on := p.Animations(b, false); len(on) != 1 || on[0] != tr {
		t.Errorf("animations of #b: %d", len(on))
	}
	if err := tr.Pause(); err != nil || tr.PlayState() != PlayStateRunning {
		t.Errorf("a CSS animation view obeyed pause: %v %v", err, tr.PlayState())
	}
}
