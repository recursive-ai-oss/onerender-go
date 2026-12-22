package onerender

import "math"

// Read-only views of CSS animations and transitions as Animation objects
// (Web Animations 1 getAnimations returns them: CSSAnimation and
// CSSTransition).

// cssView returns the Animation that stands for a CSS effect, refreshed to
// the effect's present timing. pseudo is the pseudo-element name without
// colons, "" for the element.
func (p *Page) cssView(x *effect, owner NodeID, pseudo string, origin AnimationOrigin) *Animation {
	a := x.view
	if a == nil {
		a = &Animation{p: p, origin: origin, rate: 1, eff: x}
		x.view = a
	}
	a.name = x.name
	a.target = owner
	a.pseudo = ""
	if pseudo != "" {
		a.pseudo = "::" + pseudo
	}
	t := AnimationTiming{Delay: x.delay, Duration: x.dur, Iterations: x.iters, Easing: "linear"}
	switch {
	case x.trans:
		t.Iterations, t.Fill = 1, FillBackwards
	case x.fill == fillBackwards|fillForwards:
		t.Fill = FillBoth
	case x.fill == fillBackwards:
		t.Fill = FillBackwards
	case x.fill == fillForwards:
		t.Fill = FillForwards
	default:
		t.Fill = FillNone
	}
	switch x.dir {
	case dirReverse:
		t.Direction = PlaybackReverse
	case dirAlternate:
		t.Direction = PlaybackAlternate
	case dirAlternateReverse:
		t.Direction = PlaybackAlternateReverse
	}
	a.timing = t
	return a
}

func (a *Animation) cssPlayState() PlayState {
	x := a.eff
	switch {
	case x.paused:
		return PlayStatePaused
	case x.phaseAt(x.localTime(a.p.Time())) == phaseAfter:
		return PlayStateFinished
	}
	return PlayStateRunning
}

func (a *Animation) cssTime() (float64, bool) {
	return a.eff.localTime(a.p.Time()), true
}

// cssKeyframes lists the keyframes of a transition (its two ends) or of the
// keyframes of a CSS animation as the effect holds them.
func (a *Animation) cssKeyframes() []ComputedKeyframe {
	x := a.eff
	if x.trans {
		return []ComputedKeyframe{
			{offset: 0, hasOffset: true, ComputedOffset: 0, Easing: x.ease.String(), Values: map[string]string{x.name: x.from}},
			{offset: 1, hasOffset: true, ComputedOffset: 1, Easing: "linear", Values: map[string]string{x.name: x.to}},
		}
	}
	var offs []float64
	for _, pn := range x.props {
		for _, k := range x.frames[pn] {
			found := false
			for _, o := range offs {
				if o == k.off {
					found = true
				}
			}
			if !found {
				offs = append(offs, k.off)
			}
		}
	}
	sortFloats(offs)
	out := make([]ComputedKeyframe, len(offs))
	for i, o := range offs {
		o := o
		k := ComputedKeyframe{offset: o, hasOffset: true, ComputedOffset: o, Easing: "linear", Values: map[string]string{}}
		for _, pn := range x.props {
			for _, f := range x.frames[pn] {
				if f.off == o {
					k.Values[pn] = f.val
					k.Easing = f.ease.String()
				}
			}
		}
		out[i] = k
	}
	return out
}

func sortFloats(a []float64) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// relevantCSS is "current or in effect" for a CSS effect view.
func (a *Animation) relevantCSS() bool {
	ct, _ := a.cssTime()
	c := computeFx(a.timing, ct, true, false)
	return c.hasProgress || c.phase == phaseBefore || c.phase == phaseActive || math.IsInf(ct, 0)
}
