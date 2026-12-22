package onerender

import (
	"errors"
	"math"
	"sort"
)

// Script animations: Web Animations 1 on the page's host clock. An Animation
// made by [Page.Animate] has a play state machine (play, pause, finish,
// cancel, reverse, a playback rate, a current time that can be set), timing
// that resolves as the specification's computed timing does, keyframes, and
// events. The animation runs on the document timeline, whose time is
// [Page.Time]. Where the specification waits for the next frame before a
// play or pause takes hold (the "pending" state), this implementation applies
// it at once, so Pending is always false.

// AnimationOrigin says what made an animation.
type AnimationOrigin uint8

const (
	// AnimationOriginScript is an animation made by [Page.Animate].
	AnimationOriginScript AnimationOrigin = iota
	// AnimationOriginCSSAnimation is one a CSS animation-name made.
	AnimationOriginCSSAnimation
	// AnimationOriginCSSTransition is one a CSS transition made.
	AnimationOriginCSSTransition
)

// PlayState is the play state of an animation.
type PlayState uint8

const (
	// PlayStateIdle: no current time and no start time (never played, or cancelled).
	PlayStateIdle PlayState = iota
	// PlayStateRunning: the current time follows the clock (also with a playback rate of 0).
	PlayStateRunning
	// PlayStatePaused: the current time is held.
	PlayStatePaused
	// PlayStateFinished: the current time is at the end in the direction of play.
	PlayStateFinished
)

// ReplaceState says whether an animation still takes part in the cascade
// (Web Animations 1 section 5.5).
type ReplaceState uint8

const (
	// ReplaceActive is the zero value: the animation is not replaced.
	ReplaceActive ReplaceState = iota
	// ReplacePersisted: it was kept with [Animation.Persist].
	ReplacePersisted
	// ReplaceRemoved: a later finished animation overrides everything it
	// animates; it no longer applies and is not listed by [Page.Animations].
	ReplaceRemoved
)

// FillMode is the fill of an animation's timing.
type FillMode uint8

const (
	// FillAuto is the zero value; it behaves as FillNone and is reported as "auto".
	FillAuto FillMode = iota
	FillNone
	FillForwards
	FillBackwards
	FillBoth
)

// PlaybackDirection is the direction of an animation's iterations.
type PlaybackDirection uint8

const (
	PlaybackNormal PlaybackDirection = iota
	PlaybackReverse
	PlaybackAlternate
	PlaybackAlternateReverse
)

// CompositeOperation is how an effect combines with the underlying value.
type CompositeOperation uint8

const (
	// CompositeAuto is the zero value.
	CompositeAuto CompositeOperation = iota
	CompositeReplace
	CompositeAdd
	CompositeAccumulate
)

// AnimationTiming is the timing of a keyframe effect (EffectTiming).
type AnimationTiming struct {
	// Delay and EndDelay are in ms.
	Delay, EndDelay float64
	Fill            FillMode
	IterationStart  float64
	// Iterations is how many times the effect repeats, [math.Inf] for ever;
	// zero is taken as the default 1.
	Iterations float64
	// Duration of one iteration in ms; zero (also the default "auto") makes
	// the effect instant.
	Duration  float64
	Direction PlaybackDirection
	// Easing is a CSS easing function applied to the progress of each
	// iteration; "" is linear.
	Easing string
}

// Keyframe is one keyframe of a script animation.
type Keyframe struct {
	// Offset is the keyframe's position in 0..1, when HasOffset is set; a
	// keyframe without one is spread evenly between its neighbours.
	Offset    float64
	HasOffset bool
	// Easing applies from this keyframe to the next; "" is linear.
	Easing    string
	Composite CompositeOperation
	// Values maps CSS property names (not camel case) to their values. A
	// name that is not an animatable property is ignored.
	Values map[string]string
}

// AnimateOptions are the options of [Page.Animate].
type AnimateOptions struct {
	AnimationTiming
	// Pseudo animates a pseudo-element of the target ("::before", "::after",
	// "::marker", ...); "" the element itself.
	Pseudo string
	// Composite is the effect's composite operation.
	Composite CompositeOperation
}

// AnimationError is the error of an animation call that Web Animations
// defines an exception for. Name is that exception's name, for display; match
// the kind with errors.Is against [ErrAnimationInvalidState],
// [ErrAnimationNotSupported] or [ErrAnimationType].
type AnimationError struct {
	Name string
	Msg  string
}

// Error returns "onerender: animation: " followed by the exception name and
// the message.
func (e *AnimationError) Error() string { return "onerender: animation: " + e.Name + ": " + e.Msg }

// Unwrap returns the sentinel of the exception's kind, or nil for a name that
// has none.
func (e *AnimationError) Unwrap() error {
	switch e.Name {
	case "InvalidStateError":
		return ErrAnimationInvalidState
	case "NotSupportedError":
		return ErrAnimationNotSupported
	case "TypeError":
		return ErrAnimationType
	}
	return nil
}

// The kinds of [AnimationError], matched with errors.Is.
var (
	// ErrAnimationInvalidState is the InvalidStateError of Web Animations: the
	// call is not allowed in the animation's state (finishing an infinite
	// animation, pausing one at its end, too many animations).
	ErrAnimationInvalidState = errors.New("onerender: animation: invalid state")
	// ErrAnimationNotSupported is the NotSupportedError of Web Animations: the
	// request is valid but this page cannot do it.
	ErrAnimationNotSupported = errors.New("onerender: animation: not supported")
	// ErrAnimationType is the TypeError of Web Animations: an argument is
	// invalid (timing, easing, keyframe offset, playback rate, time, composite).
	ErrAnimationType = errors.New("onerender: animation: invalid argument")
)

// ErrAnimationNoNode is returned by [Page.Animate] for a target that is not an
// element of a document page, or has no style to animate.
var ErrAnimationNoNode = errors.New("onerender: animation target is not a styled element")

func animTypeError(msg string) error  { return &AnimationError{"TypeError", msg} }
func animStateError(msg string) error { return &AnimationError{"InvalidStateError", msg} }

// AnimationEvent is an event of an animation: Type is "finish", "cancel" or
// "remove".
type AnimationEvent struct {
	Animation    *Animation
	Type         string
	TimelineTime float64

	currentTime    float64
	hasCurrentTime bool
}

// CurrentTime returns the animation's current time when the event fired, and
// false when it was unresolved (cancel).
func (e AnimationEvent) CurrentTime() (float64, bool) { return e.currentTime, e.hasCurrentTime }

// Animation is an animation: a script animation made by [Page.Animate], or a
// read-only view of a CSS animation or transition ([Page.Animations]).
// Methods that control playback return an *[AnimationError] named
// "InvalidStateError" where the specification throws, and do nothing on a CSS
// origin animation.
type Animation struct {
	p      *Page
	seq    int
	origin AnimationOrigin
	name   string
	target NodeID
	pseudo string
	timing AnimationTiming
	comp   CompositeOperation
	kfs    []Keyframe
	rate   float64

	start, hold       float64
	hasStart, hasHold bool
	prev              float64
	hasPrev           bool
	replace           ReplaceState
	finished          bool // the finish event has been queued for the present finished state
	gone              bool // detached from the page (the target left the document)

	eff *effect // what the engine renders (script) or reads (CSS)
}

// scriptAnims is a page's list of script animations in creation order.
type scriptAnims struct {
	list     []*Animation
	events   []AnimationEvent
	listener func(AnimationEvent)
	seq      int
}

func (p *Page) scripts() *scriptAnims {
	if p.sa == nil {
		p.sa = &scriptAnims{}
	}
	return p.sa
}

// AnimationListener receives the events of script animations; see
// [Page.SetAnimationListener]. It is called on the goroutine that drives the
// page.
type AnimationListener func(AnimationEvent)

// SetAnimationListener sets the function that receives the finish, cancel
// and remove events of script animations. Events are queued when they happen
// and delivered, in the order they happened, when the host's clock advances
// or a frame runs ([Page.Advance], [Page.SetTime], [Page.Frame]). nil removes
// the listener (events are dropped).
func (p *Page) SetAnimationListener(fn AnimationListener) { p.scripts().listener = fn }

const maxScriptAnims = 100000

// Animate makes a keyframe effect on the element (or its pseudo-element) and
// plays it from the start, as Element.animate does (Web Animations 1
// section 6.5). It returns a TypeError [AnimationError] for an invalid timing
// or keyframes (an offset outside 0..1 or out of order, an unparsable
// easing, a negative duration or iteration count), and [ErrAnimationNoNode]
// for a target with no style. Keyframe values are CSS property values; the
// ones the page cannot animate are ignored.
func (p *Page) Animate(target NodeID, kfs []Keyframe, o AnimateOptions) (*Animation, error) {
	t := o.AnimationTiming
	if t.Iterations == 0 {
		t.Iterations = 1
	}
	if err := validateTiming(&t); err != nil {
		return nil, err
	}
	kfs, err := validateKeyframes(kfs)
	if err != nil {
		return nil, err
	}
	p.Layout()
	if !p.tree.valid(target) || p.tree.Kind(target) != NodeElement || !p.DOMNode(target).Valid() {
		return nil, ErrAnimationNoNode
	}
	id := target
	if o.Pseudo != "" {
		if id = p.pseudoNodeOf(target, o.Pseudo); id == NoNode {
			return nil, ErrAnimationNoNode
		}
	}
	e := p.animEng()
	an := e.nodes[id]
	if an == nil || an.cs == nil || an.base == nil {
		if !e.adopt(id) {
			return nil, ErrAnimationNoNode
		}
		an = e.nodes[id]
	}
	s := p.scripts()
	if len(s.list) >= maxScriptAnims {
		return nil, animStateError("too many animations")
	}
	s.seq++
	a := &Animation{p: p, seq: s.seq, origin: AnimationOriginScript, target: target, pseudo: o.Pseudo, timing: t, comp: o.Composite, kfs: kfs, rate: 1}
	a.eff = &effect{sa: a, phase: phaseIdle}
	an.scripts = append(an.scripts, a.eff)
	s.list = append(s.list, a)
	a.play(true)
	return a, nil
}

func validateTiming(t *AnimationTiming) error {
	if math.IsNaN(t.Duration) || t.Duration < 0 || math.IsNaN(t.Iterations) || t.Iterations < 0 || math.IsNaN(t.IterationStart) ||
		t.IterationStart < 0 || math.IsNaN(t.Delay) || math.IsInf(t.Delay, 0) || math.IsNaN(t.EndDelay) || math.IsInf(t.EndDelay, 0) {
		return animTypeError("invalid timing")
	}
	if t.Easing != "" {
		if _, ok := ParseEasing(t.Easing); !ok {
			return animTypeError("invalid easing")
		}
	}
	return nil
}

func validateKeyframes(in []Keyframe) ([]Keyframe, error) {
	out := make([]Keyframe, len(in))
	last := 0.0
	for i, k := range in {
		if k.HasOffset {
			o := k.Offset
			if !(o >= 0 && o <= 1) || o < last {
				return nil, animTypeError("keyframe offset out of range or order")
			}
			last = o
		} else {
			k.Offset = 0
		}
		if k.Easing != "" {
			if _, ok := ParseEasing(k.Easing); !ok {
				return nil, animTypeError("invalid keyframe easing")
			}
		}
		vals := make(map[string]string, len(k.Values))
		for n, v := range k.Values {
			if animatableName(n) {
				vals[n] = trimSpace(v)
			}
		}
		k.Values = vals
		out[i] = k
	}
	return out, nil
}

// animatableName reports whether the engine can animate a property.
func animatableName(n string) bool {
	if isCustomName(n) {
		return true
	}
	if _, ok := valKinds[n]; ok {
		return true
	}
	for _, d := range discreteProps {
		if d == n {
			return true
		}
	}
	_, sh := shorthandParts[n]
	return sh
}

// adopt gives the engine a node for an element that no CSS motion made one
// for: its computed style and typed style, so effects can be laid over it.
func (e *animEngine) adopt(id NodeID) bool {
	p := e.p
	n := p.DOMNode(id)
	if pn := &p.tree.nodes[id]; pn.pseudo != PseudoNone {
		n = p.DOMNode(pn.owner)
	}
	if !n.Valid() {
		return false
	}
	var cs = p.styles.ComputedStyle(n)
	if pn := &p.tree.nodes[id]; pn.pseudo != PseudoNone {
		cs = p.styles.PseudoStyle(n, pseudoTags[pn.pseudo][2:])
	}
	st := p.tree.Style(id)
	if cs == nil || st == nil {
		return false
	}
	an := e.nodes[id]
	if an == nil {
		an = e.add(id)
		if pn := &p.tree.nodes[id]; pn.pseudo != PseudoNone {
			an.pseudo = pseudoTags[pn.pseudo][2:]
		}
	}
	base := new(Style)
	*base = *st
	an.cs, an.base, an.base0 = cs, base, nil
	an.instOK = true
	an.hidden = base.Display == DisplayNone
	return true
}

// ---- state ----

func (a *Animation) now() float64 { return a.p.Time() }

// ct is the animation's current time: the held time, or the time since the
// start scaled by the playback rate.
func (a *Animation) ct(now float64) (float64, bool) {
	if a.hasHold {
		return a.hold, true
	}
	if a.hasStart {
		return float64((now - a.start) * a.rate), true
	}
	return 0, false
}

func (a *Animation) activeDuration() float64 {
	d, it := a.timing.Duration, a.timing.Iterations
	if d == 0 || it == 0 {
		return 0
	}
	if math.IsInf(it, 1) {
		return math.Inf(1)
	}
	return float64(d * it)
}

// effectEnd is the end time of the effect: delay, active duration and end
// delay, not below zero.
func (a *Animation) effectEnd() float64 {
	return math.Max(a.timing.Delay+a.activeDuration()+a.timing.EndDelay, 0)
}

func (a *Animation) playState(now float64) PlayState {
	ct, ok := a.ct(now)
	switch {
	case !ok && !a.hasStart:
		return PlayStateIdle
	case !a.hasStart:
		return PlayStatePaused
	case ok && (a.rate > 0 && ct >= a.effectEnd() || a.rate < 0 && ct <= 0):
		return PlayStateFinished
	}
	return PlayStateRunning
}

// queue adds an event for delivery at the next clock step or frame.
func (a *Animation) queue(typ string) {
	if a.origin != AnimationOriginScript {
		return
	}
	now := a.now()
	ev := AnimationEvent{Animation: a, Type: typ, TimelineTime: now}
	if ct, ok := a.ct(now); ok && typ != "cancel" {
		ev.currentTime, ev.hasCurrentTime = ct, true
	}
	s := a.p.scripts()
	if len(s.events) < 1<<16 {
		s.events = append(s.events, ev)
	}
}

// touch tells the engine the effect's value may have changed.
func (a *Animation) touch() {
	e := a.p.anim
	if e == nil {
		return
	}
	id := a.node()
	if an := e.nodes[id]; an != nil {
		an.stale, an.listStale = true, true
		an.comp = nil
	}
}

// node is the styled node the effect applies to.
func (a *Animation) node() NodeID {
	if a.pseudo != "" {
		return a.p.pseudoNodeOf(a.target, a.pseudo)
	}
	return a.target
}

// updateFinished is "update an animation's finished state" (Web Animations 1
// section 4.4.14): it settles the held time at the end of play and queues the
// finish event once per arrival.
func (a *Animation) updateFinished(didSeek bool) {
	now := a.now()
	var uct float64
	uok := false
	if didSeek {
		uct, uok = a.ct(now)
	} else if a.hasStart {
		uct, uok = float64((now-a.start)*a.rate), true
	}
	if uok && a.hasStart {
		end := a.effectEnd()
		switch {
		case a.rate > 0 && uct >= end:
			switch {
			case didSeek:
				a.hold = uct
			case a.hasPrev:
				a.hold = math.Max(a.prev, end)
			default:
				a.hold = end
			}
			a.hasHold = true
		case a.rate < 0 && uct <= 0:
			switch {
			case didSeek:
				a.hold = uct
			case a.hasPrev:
				a.hold = math.Min(a.prev, 0)
			default:
				a.hold = 0
			}
			a.hasHold = true
		case a.rate != 0:
			if didSeek && a.hasHold {
				a.start = now - a.hold/a.rate
			}
			a.hasHold = false
		}
	}
	a.prev, a.hasPrev = a.ct(now)
	fin := a.playState(now) == PlayStateFinished
	if fin && !a.finished {
		a.finished = true
		a.queue("finish")
	} else if !fin {
		a.finished = false
	}
}

// seek is "silently set the current time".
func (a *Animation) seek(t float64) {
	now := a.now()
	if a.hasHold || !a.hasStart || a.rate == 0 {
		a.hold, a.hasHold = t, true
	} else {
		a.start = now - t/a.rate
	}
	a.hasPrev = false
}

// play is "play an animation" with a pending playback rate already applied
// by the caller. autoRewind is the argument of that name.
func (a *Animation) play(autoRewind bool) error {
	now := a.now()
	ct, ok := a.ct(now)
	end := a.effectEnd()
	seekT, seeking := 0.0, false
	switch {
	case a.rate > 0 && autoRewind && (!ok || ct < 0 || ct >= end):
		seekT, seeking = 0, true
	case a.rate < 0 && autoRewind && (!ok || ct <= 0 || ct > end):
		if math.IsInf(end, 1) {
			return animStateError("cannot play backwards an infinite animation")
		}
		seekT, seeking = end, true
	case a.rate == 0 && !ok:
		seekT, seeking = 0, true
	}
	if seeking {
		a.hold, a.hasHold = seekT, true
	}
	if a.hasHold {
		a.hasStart = false
		// The ready step: start so that the time carries on from the hold.
		if a.rate != 0 {
			a.start = now - a.hold/a.rate
		} else {
			a.start = now
		}
		a.hasStart = true
		if a.rate != 0 {
			a.hasHold = false
		}
	}
	a.updateFinished(false)
	a.touch()
	return nil
}

// Play starts or resumes the animation (Animation.play): from the start when
// it has finished in the direction of play, otherwise where it is. It
// returns an InvalidStateError for an infinite animation played backwards.
func (a *Animation) Play() error {
	if a.origin != AnimationOriginScript {
		return nil
	}
	return a.play(true)
}

// Pause holds the animation at its current time (Animation.pause); an animation
// with no current time is held at the start (the end when the rate is negative).
func (a *Animation) Pause() error {
	if a.origin != AnimationOriginScript {
		return nil
	}
	now := a.now()
	if a.playState(now) == PlayStatePaused {
		return nil
	}
	if _, ok := a.ct(now); !ok {
		if a.rate >= 0 {
			a.hold, a.hasHold = 0, true
		} else {
			end := a.effectEnd()
			if math.IsInf(end, 1) {
				return animStateError("cannot pause an infinite animation at its end")
			}
			a.hold, a.hasHold = end, true
		}
	}
	if !a.hasHold {
		a.hold, _ = a.ct(now)
		a.hasHold = true
	}
	a.hasStart = false
	a.updateFinished(false)
	a.touch()
	return nil
}

// Finish moves the animation to its end in the direction of play
// (Animation.finish). It returns an InvalidStateError for a playback rate of
// 0 and for an infinite animation played forwards.
func (a *Animation) Finish() error {
	if a.origin != AnimationOriginScript {
		return nil
	}
	if a.rate == 0 {
		return animStateError("cannot finish an animation with a playback rate of 0")
	}
	end := a.effectEnd()
	if a.rate > 0 && math.IsInf(end, 1) {
		return animStateError("cannot finish an infinite animation")
	}
	limit := 0.0
	if a.rate > 0 {
		limit = end
	}
	a.seek(limit)
	now := a.now()
	if !a.hasStart {
		a.start, a.hasStart = now-limit/a.rate, true
	}
	a.updateFinished(true)
	a.touch()
	return nil
}

// Cancel makes the animation idle: it applies no more and has no times; a
// cancel event is queued unless it was idle already (Animation.cancel).
func (a *Animation) Cancel() {
	if a.origin != AnimationOriginScript {
		return
	}
	if a.playState(a.now()) != PlayStateIdle {
		a.hasHold, a.hasStart = false, false
		a.queue("cancel")
	}
	a.hasHold, a.hasStart, a.hasPrev = false, false, false
	a.finished = false
	a.touch()
}

// Reverse plays the animation the other way round (Animation.reverse): the
// playback rate changes sign and the animation plays, from the end if it was
// at the start.
func (a *Animation) Reverse() error {
	if a.origin != AnimationOriginScript {
		return nil
	}
	old := a.rate
	a.changeRate(-a.rate, false)
	if err := a.play(true); err != nil {
		a.changeRate(old, false)
		return err
	}
	return nil
}

// changeRate sets the playback rate keeping the current time; with seekHold
// the held time is kept as a held time. It is the shared body of the rate
// setter and reverse.
func (a *Animation) changeRate(r float64, update bool) {
	now := a.now()
	prev, ok := a.ct(now)
	a.rate = r
	if ok {
		a.seek(prev)
		if update {
			a.updateFinished(true)
		}
	}
}

// SetPlaybackRate sets the playback rate (Animation.playbackRate): the
// current time carries on from where it is at the new speed. Negative runs
// backwards; 0 holds.
func (a *Animation) SetPlaybackRate(r float64) error {
	if a.origin != AnimationOriginScript {
		return nil
	}
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return animTypeError("invalid playback rate")
	}
	a.changeRate(r, true)
	a.touch()
	return nil
}

// UpdatePlaybackRate changes the playback rate without a visible jump
// (Animation.updatePlaybackRate); the new rate applies at once.
func (a *Animation) UpdatePlaybackRate(r float64) error {
	if a.origin != AnimationOriginScript {
		return nil
	}
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return animTypeError("invalid playback rate")
	}
	now := a.now()
	switch a.playState(now) {
	case PlayStateIdle, PlayStatePaused:
		a.rate = r
	case PlayStateFinished:
		if uct := float64((now - a.start) * a.rate); a.hasStart && r != 0 {
			a.start = now - uct/r
		}
		a.rate = r
		a.hasHold = false
		a.updateFinished(false)
	default:
		// Running: carry on from the time the animation has now.
		ct, _ := a.ct(now)
		a.rate = r
		if r != 0 {
			a.start = now - ct/r
			a.hasHold = false
		} else {
			a.hold, a.hasHold = ct, true
			a.start = now
		}
		a.updateFinished(false)
	}
	a.touch()
	return nil
}

// Persist keeps the animation applying even when later animations replace it
// (Animation.persist).
func (a *Animation) Persist() {
	if a.origin == AnimationOriginScript {
		a.replace = ReplacePersisted
		a.touch()
	}
}

// SetCurrentTime sets the current time in ms (Animation.currentTime): a held
// animation stays held at it, a running one carries on from it, a finished
// one that is then not at its end runs again. Not a number is a TypeError.
func (a *Animation) SetCurrentTime(t float64) error {
	if a.origin != AnimationOriginScript {
		return nil
	}
	if math.IsNaN(t) || math.IsInf(t, 0) {
		return animTypeError("invalid current time")
	}
	a.seek(t)
	a.updateFinished(true)
	a.touch()
	return nil
}

// SetStartTime sets the start time in ms on the document timeline
// (Animation.startTime): the animation then plays from it, and its current
// time is the time since it at the playback rate.
func (a *Animation) SetStartTime(t float64) error {
	if a.origin != AnimationOriginScript {
		return nil
	}
	if math.IsNaN(t) || math.IsInf(t, 0) {
		return animTypeError("invalid start time")
	}
	a.start, a.hasStart = t, true
	if a.rate != 0 {
		a.hasHold = false
	} else if !a.hasHold {
		a.hold, a.hasHold = 0, true
	}
	a.hasPrev = false
	a.updateFinished(true)
	a.touch()
	return nil
}

// SetTiming updates the effect's timing (AnimationEffect.updateTiming): the
// values given replace the old ones; as in Animate a zero Iterations is 1.
func (a *Animation) SetTiming(t AnimationTiming) error {
	if a.origin != AnimationOriginScript {
		return nil
	}
	if t.Iterations == 0 {
		t.Iterations = 1
	}
	if err := validateTiming(&t); err != nil {
		return err
	}
	a.timing = t
	a.updateFinished(false)
	a.touch()
	return nil
}

// SetKeyframes replaces the effect's keyframes (KeyframeEffect.setKeyframes).
func (a *Animation) SetKeyframes(kfs []Keyframe) error {
	if a.origin != AnimationOriginScript {
		return nil
	}
	k, err := validateKeyframes(kfs)
	if err != nil {
		return err
	}
	a.kfs = k
	a.eff.builtOn = nil
	a.touch()
	return nil
}

// SetComposite sets the effect's composite operation. An operation outside
// [CompositeAuto] to [CompositeAccumulate] is a TypeError [AnimationError]
// ([ErrAnimationType]) and changes nothing. It does nothing on a CSS origin
// animation.
func (a *Animation) SetComposite(c CompositeOperation) error {
	if c > CompositeAccumulate {
		return animTypeError("invalid composite operation")
	}
	if a.origin == AnimationOriginScript {
		a.comp = c
		a.touch()
	}
	return nil
}

// SetTarget moves the effect to another element (KeyframeEffect.target); nil
// is expressed as NoNode, which detaches the effect so it applies nowhere.
func (a *Animation) SetTarget(target NodeID) error {
	if a.origin != AnimationOriginScript {
		return nil
	}
	p := a.p
	if target != NoNode {
		if !p.tree.valid(target) || p.tree.Kind(target) != NodeElement || !p.DOMNode(target).Valid() {
			return ErrAnimationNoNode
		}
	}
	a.detach()
	a.target, a.pseudo, a.gone = target, "", target == NoNode
	if target != NoNode {
		e := p.animEng()
		id := a.node()
		an := e.nodes[id]
		if an == nil || an.cs == nil {
			if !e.adopt(id) {
				a.gone = true
				return ErrAnimationNoNode
			}
			an = e.nodes[id]
		}
		a.eff.builtOn = nil
		an.scripts = append(an.scripts, a.eff)
		a.touch()
	}
	return nil
}

// detach takes the effect off its element.
func (a *Animation) detach() {
	e := a.p.anim
	if e == nil || a.target == NoNode {
		return
	}
	if an := e.nodes[a.node()]; an != nil {
		an.scripts = removeEffect(an.scripts, a.eff)
		an.stale, an.listStale, an.comp = true, true, nil
	}
}

// ---- reading ----

// Origin says what made the animation.
func (a *Animation) Origin() AnimationOrigin { return a.origin }

// Name is the animation-name of a CSS animation, the property of a CSS
// transition, "" for a script animation.
func (a *Animation) Name() string { return a.name }

// Target is the element the effect applies to and the pseudo-element name
// ("::before", "") it is on.
func (a *Animation) Target() (NodeID, string) { return a.target, a.pseudo }

// PlayState is the animation's play state now.
func (a *Animation) PlayState() PlayState {
	if a.origin != AnimationOriginScript {
		return a.cssPlayState()
	}
	return a.playState(a.now())
}

// ReplaceState is whether the animation has been replaced by later ones.
func (a *Animation) ReplaceState() ReplaceState { return a.replace }

// PlaybackRate is the playback rate.
func (a *Animation) PlaybackRate() float64 { return a.rate }

// Pending is always false: playing and pausing take hold at once.
func (a *Animation) Pending() bool { return false }

// CurrentTime is the animation's current time in ms and whether it has one.
func (a *Animation) CurrentTime() (float64, bool) {
	if a.origin != AnimationOriginScript {
		return a.cssTime()
	}
	return a.ct(a.now())
}

// StartTime is the start time in ms on the document timeline and whether it
// is resolved (a paused or idle animation has none).
func (a *Animation) StartTime() (float64, bool) {
	if a.origin != AnimationOriginScript {
		return a.eff.start, !a.eff.paused
	}
	return a.start, a.hasStart
}

// Timing is the effect's timing as it was set, with the easing written as
// the getters of Web Animations write it ("cubic-bezier(0.1, 0.7, 1, 0.1)",
// "steps(2)").
func (a *Animation) Timing() AnimationTiming {
	t := a.timing
	t.Easing = easingSpec(t.Easing)
	return t
}

// ComputedTiming is the effect's computed timing (AnimationEffect.getComputedTiming).
// The optional values are read with LocalTime, Progress and CurrentIteration,
// which report false while the value is unresolved.
type ComputedTiming struct {
	EndTime        float64
	ActiveDuration float64

	localTime, progress, iteration          float64
	hasLocalTime, hasProgress, hasIteration bool
}

// LocalTime is the animation's current time, and false when it is unresolved.
func (c ComputedTiming) LocalTime() (float64, bool) { return c.localTime, c.hasLocalTime }

// Progress is the progress through the current iteration after the easing,
// and false when the effect does not apply.
func (c ComputedTiming) Progress() (float64, bool) { return c.progress, c.hasProgress }

// CurrentIteration is the iteration number, and false when the effect does
// not apply.
func (c ComputedTiming) CurrentIteration() (float64, bool) { return c.iteration, c.hasIteration }

// ComputedTiming resolves the effect's timing at the animation's current
// time: the progress through the current iteration after the easing, and the
// iteration number, are nil when the effect does not apply (before the start
// without a backwards fill, after the end without a forwards fill, idle).
func (a *Animation) ComputedTiming() ComputedTiming {
	ct, ok := a.CurrentTime()
	var c computedFx
	if a.origin == AnimationOriginScript {
		c = computeFx(a.timing, ct, ok, a.rate < 0)
	} else {
		c = computeFx(a.timing, ct, ok, false)
	}
	out := ComputedTiming{EndTime: c.end, ActiveDuration: c.activeDur}
	if ok {
		out.localTime, out.hasLocalTime = ct, true
	}
	if c.hasProgress {
		out.progress, out.iteration = c.progress, c.iteration
		out.hasProgress, out.hasIteration = true, true
	}
	return out
}

// Keyframes returns the keyframes with their offsets spread (ComputedOffset),
// easing and composite operation, and their values by property name.
type ComputedKeyframe struct {
	ComputedOffset float64
	Easing         string
	Composite      CompositeOperation
	Values         map[string]string

	offset    float64
	hasOffset bool
}

// Offset is the specified offset, and false when it was not given.
func (k ComputedKeyframe) Offset() (float64, bool) { return k.offset, k.hasOffset }

// Keyframes returns the effect's keyframes as getKeyframes does.
func (a *Animation) Keyframes() []ComputedKeyframe {
	if a.origin != AnimationOriginScript {
		return a.cssKeyframes()
	}
	offs := spreadOffsets(a.kfs)
	out := make([]ComputedKeyframe, len(a.kfs))
	for i, k := range a.kfs {
		ease := "linear"
		if k.Easing != "" {
			ease = easingSpec(k.Easing)
		}
		vals := make(map[string]string, len(k.Values))
		for n, v := range k.Values {
			vals[n] = v
		}
		ck := ComputedKeyframe{ComputedOffset: offs[i], Easing: ease, Composite: k.Composite, Values: vals}
		if k.HasOffset {
			ck.offset, ck.hasOffset = k.Offset, true
		}
		out[i] = ck
	}
	return out
}

// Composite is the effect's composite operation.
func (a *Animation) Composite() CompositeOperation { return a.comp }

// spreadOffsets computes each keyframe's offset: the specified one, or evenly
// spread between the neighbours that have one (first 0 and last 1 when
// unspecified).
func spreadOffsets(kfs []Keyframe) []float64 {
	n := len(kfs)
	out := make([]float64, n)
	if n == 0 {
		return out
	}
	known := make([]bool, n)
	for i, k := range kfs {
		if k.HasOffset {
			out[i], known[i] = k.Offset, true
		}
	}
	if !known[0] {
		out[0], known[0] = 0, true
		if n == 1 {
			out[0] = 1
		}
	}
	if n > 1 && !known[n-1] {
		out[n-1], known[n-1] = 1, true
	}
	for i := 0; i < n; i++ {
		if known[i] {
			continue
		}
		j := i
		for !known[j] {
			j++
		}
		lo, hi := out[i-1], out[j]
		for k := i; k < j; k++ {
			out[k] = lo + float64(k-i+1)*(hi-lo)/float64(j-i+1)
		}
		i = j
	}
	return out
}

// ---- computed timing ----

type computedFx struct {
	end, activeDur float64
	hasProgress    bool
	progress       float64
	iteration      float64
	phase          int8
}

// computeFx is the computed timing of Web Animations 1 section 4.5 for the
// timing t at local time lt (when ok). backwards is the direction of the
// animation (a negative playback rate), which decides the phase at a boundary.
func computeFx(t AnimationTiming, lt float64, ok, backwards bool) computedFx {
	var c computedFx
	iters := t.Iterations
	if iters == 0 {
		iters = 1
	}
	switch {
	case t.Duration == 0 || iters == 0:
		c.activeDur = 0
	case math.IsInf(iters, 1):
		c.activeDur = math.Inf(1)
	default:
		c.activeDur = float64(t.Duration * iters)
	}
	c.end = math.Max(t.Delay+c.activeDur+t.EndDelay, 0)
	c.phase = phaseIdle
	if !ok {
		return c
	}
	before := math.Max(math.Min(t.Delay, c.end), 0)
	after := math.Max(math.Min(t.Delay+c.activeDur, c.end), 0)
	switch {
	case lt < before || backwards && lt == before:
		c.phase = phaseBefore
	case lt > after || !backwards && lt == after:
		c.phase = phaseAfter
	default:
		c.phase = phaseActive
	}
	fill := t.Fill
	var active float64
	switch c.phase {
	case phaseBefore:
		if fill != FillBackwards && fill != FillBoth {
			return c
		}
		active = 0
	case phaseActive:
		active = lt - t.Delay
	default:
		if fill != FillForwards && fill != FillBoth {
			return c
		}
		active = math.Max(math.Min(lt-t.Delay, c.activeDur), 0)
	}
	var overall float64
	switch {
	case t.Duration == 0:
		if c.phase == phaseBefore {
			overall = 0
		} else {
			overall = iters
		}
	default:
		overall = active / t.Duration
	}
	overall += t.IterationStart
	var simple float64
	if math.IsInf(overall, 1) {
		simple = math.Mod(t.IterationStart, 1)
	} else {
		simple = math.Mod(overall, 1)
	}
	if simple == 0 && (c.phase == phaseAfter || c.phase == phaseActive && active == c.activeDur) && iters != 0 {
		simple = 1
	}
	var cur float64
	switch {
	case c.phase == phaseAfter && math.IsInf(iters, 1):
		cur = math.Inf(1)
	case simple == 1:
		cur = math.Floor(overall) - 1
	default:
		cur = math.Floor(overall)
	}
	dir := t.Direction
	rev := false
	switch dir {
	case PlaybackReverse:
		rev = true
	case PlaybackAlternate:
		rev = !math.IsInf(cur, 1) && math.Mod(cur, 2) == 1
	case PlaybackAlternateReverse:
		rev = math.IsInf(cur, 1) || math.Mod(cur, 2) == 0
	}
	directed := simple
	if rev {
		directed = 1 - simple
	}
	e, _ := ParseEasing(t.Easing)
	if t.Easing == "" {
		e = Easing{}
	}
	c.progress = e.At(directed, c.phase == phaseBefore && !backwards || c.phase == phaseAfter && backwards)
	c.iteration, c.hasProgress = cur, true
	return c
}

// ---- the page's list ----

// Animations returns the animations that are relevant to the target (Web
// Animations 1 getAnimations): current or in effect, and not removed. With
// target NoNode it is the whole document; with an element, the animations on
// it, and with subtree also those on its descendants and their
// pseudo-elements. They are in composite order: CSS transitions, CSS
// animations, then script animations by creation. CSS animations and
// transitions come as read-only views, the same object while they last.
func (p *Page) Animations(target NodeID, subtree bool) []*Animation {
	p.Layout()
	var out []*Animation
	now := p.Time()
	within := func(id NodeID) bool {
		if target == NoNode {
			return true
		}
		for n, d := id, 0; n != NoNode && d < 1<<16; n, d = p.tree.Parent(n), d+1 {
			if n == target {
				return subtree || id == target
			}
			if !subtree {
				break
			}
		}
		return false
	}
	if e := p.anim; e != nil {
		for _, an := range e.list {
			if !p.tree.valid(an.id) || an.hidden {
				continue
			}
			owner := an.id
			if nd := &p.tree.nodes[an.id]; nd.pseudo != PseudoNone {
				owner = nd.owner
			}
			if !within(owner) || (an.pseudo != "" && !subtree && target != NoNode) {
				continue
			}
			for _, x := range an.trans {
				if !x.removed {
					if v := p.cssView(x, owner, an.pseudo, AnimationOriginCSSTransition); v.relevantCSS() {
						out = append(out, v)
					}
				}
			}
		}
		for _, an := range e.list {
			if !p.tree.valid(an.id) || an.hidden {
				continue
			}
			owner := an.id
			if nd := &p.tree.nodes[an.id]; nd.pseudo != PseudoNone {
				owner = nd.owner
			}
			if !within(owner) || (an.pseudo != "" && !subtree && target != NoNode) {
				continue
			}
			for _, x := range an.anims {
				if !x.removed {
					if v := p.cssView(x, owner, an.pseudo, AnimationOriginCSSAnimation); v.relevantCSS() {
						out = append(out, v)
					}
				}
			}
		}
	}
	if s := p.sa; s != nil {
		for _, a := range s.list {
			if a.gone || a.replace == ReplaceRemoved || !p.tree.valid(a.target) {
				continue
			}
			owner := a.target
			if !within(owner) || (a.pseudo != "" && !subtree && target != NoNode) {
				continue
			}
			if a.relevant(now) {
				out = append(out, a)
			}
		}
	}
	return out
}

// relevant is "current or in effect".
func (a *Animation) relevant(now float64) bool {
	ct, ok := a.ct(now)
	c := computeFx(a.timing, ct, ok, a.rate < 0)
	if c.hasProgress {
		return true
	}
	if !ok {
		return false
	}
	st := a.playState(now)
	switch {
	case c.phase == phaseActive && st != PlayStateFinished:
		return true
	case a.rate > 0 && c.phase == phaseBefore, a.rate < 0 && c.phase == phaseAfter:
		return true
	}
	return false
}

// ---- stepping with the clock ----

// scriptTick moves script animations along with the clock: it settles those
// that reached an end, queues finish events, removes replaced animations and
// tells the engine which elements to restyle.
func (p *Page) scriptTick() (busy int) {
	s := p.sa
	if s == nil || len(s.list) == 0 {
		return 0
	}
	now := p.Time()
	for _, a := range s.list {
		if a.gone {
			continue
		}
		st := a.playState(now)
		wasHeld := a.hasHold
		a.updateFinished(false)
		if st == PlayStateRunning && a.rate != 0 {
			busy++
			a.touch()
		} else if wasHeld != a.hasHold || st == PlayStateFinished && !wasHeld {
			a.touch()
		}
	}
	p.removeReplaced(now)
	return busy
}

// removeReplaced is "remove replaced animations": a finished animation all of
// whose properties a later finished one on the same target overrides stops
// applying and gets a remove event.
func (p *Page) removeReplaced(now float64) {
	s := p.sa
	type key struct {
		t NodeID
		p string
	}
	covered := map[key]map[string]bool{}
	var drop []*Animation
	for i := len(s.list) - 1; i >= 0; i-- {
		a := s.list[i]
		if a.gone || a.replace == ReplaceRemoved || a.playState(now) != PlayStateFinished || !p.tree.valid(a.target) {
			continue
		}
		ct, ok := a.ct(now)
		if c := computeFx(a.timing, ct, ok, a.rate < 0); !c.hasProgress {
			continue
		}
		props := a.props()
		if len(props) == 0 {
			continue
		}
		k := key{a.target, a.pseudo}
		cov := covered[k]
		if cov == nil {
			cov = map[string]bool{}
			covered[k] = cov
		}
		all := true
		for _, pn := range props {
			if !cov[pn] {
				all = false
			}
		}
		if all && a.replace == ReplaceActive {
			drop = append(drop, a)
			continue
		}
		for _, pn := range props {
			cov[pn] = true
		}
	}
	sort.Slice(drop, func(i, j int) bool { return drop[i].seq < drop[j].seq })
	for _, a := range drop {
		a.replace = ReplaceRemoved
		a.queue("remove")
		a.touch()
	}
}

// props lists the properties the keyframes set, sorted.
func (a *Animation) props() []string {
	seen := map[string]bool{}
	var out []string
	for _, k := range a.kfs {
		for n := range k.Values {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}

// flushAnimationEvents delivers the queued events.
func (p *Page) flushAnimationEvents() {
	s := p.sa
	if s == nil || len(s.events) == 0 {
		return
	}
	q := s.events
	s.events = nil
	if s.listener == nil {
		return
	}
	for _, ev := range q {
		s.listener(ev)
	}
}

// ---- the engine's side ----

// build makes the per-property frame lists the engine mixes from the
// keyframes, against the element's underlying values.
func (a *Animation) build(e *animEngine, an *animNode) {
	x := a.eff
	x.builtOn = an.cs
	x.builtBase = an.base
	x.frames = map[string][]kframe{}
	x.props = nil
	ctx := e.ctxFor(an.id, an.base, an.cs)
	x.ctx = ctx
	offs := spreadOffsets(a.kfs)
	for i, k := range a.kfs {
		ease := Easing{}
		if k.Easing != "" {
			ease, _ = ParseEasing(k.Easing)
		}
		for pn, raw := range k.Values {
			c := ctx
			if pn == "font-size" {
				c.u.fs = e.parentFont(an.id)
			}
			x.frames[pn] = append(x.frames[pn], kframe{off: offs[i], val: normalizeValue(pn, raw, c), ease: ease})
		}
	}
	for pn, fr := range x.frames {
		// Offsets are not strictly increasing, but they never decrease; the
		// sort is stable and keeps equal offsets in keyframe order.
		sort.SliceStable(fr, func(i, j int) bool { return fr[i].off < fr[j].off })
		under := ""
		if fr[0].off > 0 {
			under = e.baseText(an.id, pn, an.cs, an.base, ctx)
			fr = append([]kframe{{off: 0, val: under, ease: Easing{}}}, fr...)
		}
		if fr[len(fr)-1].off < 1 {
			if under == "" {
				under = e.baseText(an.id, pn, an.cs, an.base, ctx)
			}
			fr = append(fr, kframe{off: 1, val: under, ease: Easing{}})
		}
		x.frames[pn] = fr
		x.props = append(x.props, pn)
	}
	sort.Strings(x.props)
}

// scriptValue is the value a script effect gives prop at the page time.
func (a *Animation) scriptValue(x *effect, prop string, c animCtx) (string, bool) {
	if a.gone || a.replace == ReplaceRemoved {
		return "", false
	}
	ct, ok := a.ct(a.now())
	if !ok {
		return "", false
	}
	fx := computeFx(a.timing, ct, ok, a.rate < 0)
	if !fx.hasProgress {
		return "", false
	}
	fr := x.frames[prop]
	if len(fr) == 0 {
		return "", false
	}
	return frameValue(prop, fr, fx.progress, fx.phase == phaseBefore, c)
}

// refreshScripts rebuilds the frames of script effects whose element's style
// changed since they were built.
func (e *animEngine) refreshScripts(an *animNode) {
	for _, x := range an.scripts {
		if x.sa != nil && (x.builtOn != an.cs || x.builtBase != an.base || x.frames == nil) {
			x.sa.build(e, an)
		}
	}
}
