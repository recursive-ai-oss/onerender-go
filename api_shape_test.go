package onerender

import (
	"errors"
	"math"
	"testing"
)

func TestAnimationSetCompositeValidates(t *testing.T) {
	p := newTestPage(t, animDoc, 400, 300)
	a, err := p.Animate(byID(t, p, "a"), opacityKF("0", "1"), AnimateOptions{AnimationTiming: AnimationTiming{Duration: 100}})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetComposite(CompositeAdd); err != nil || a.Composite() != CompositeAdd {
		t.Fatalf("SetComposite(add) = %v, composite %v", err, a.Composite())
	}
	err = a.SetComposite(CompositeOperation(77))
	if !errors.Is(err, ErrAnimationType) {
		t.Fatalf("SetComposite(77) = %v, want ErrAnimationType", err)
	}
	var ae *AnimationError
	if !errors.As(err, &ae) || ae.Name != "TypeError" {
		t.Errorf("error %v is not a TypeError AnimationError", err)
	}
	if a.Composite() != CompositeAdd {
		t.Errorf("a refused composite changed the effect to %v", a.Composite())
	}
}

func TestAnimationErrorKinds(t *testing.T) {
	p := newTestPage(t, animDoc, 400, 300)
	inf, _ := p.Animate(byID(t, p, "a"), opacityKF("0", "1"), AnimateOptions{AnimationTiming: AnimationTiming{Duration: 100, Iterations: math.Inf(1)}})
	if err := inf.Finish(); !errors.Is(err, ErrAnimationInvalidState) || errors.Is(err, ErrAnimationType) {
		t.Errorf("Finish on an infinite animation = %v, want ErrAnimationInvalidState", err)
	}
	if err := inf.SetPlaybackRate(math.NaN()); !errors.Is(err, ErrAnimationType) {
		t.Errorf("SetPlaybackRate(NaN) = %v, want ErrAnimationType", err)
	}
}

func TestMediaErrorsWrapInvalidArgument(t *testing.T) {
	for _, e := range []error{ErrMediaRange, ErrRootMargin, ErrThreshold} {
		if !errors.Is(e, ErrInvalidArgument) {
			t.Errorf("%v does not match ErrInvalidArgument", e)
		}
		if len(e.Error()) < 10 || e.Error()[:10] != "onerender:" {
			t.Errorf("%q lacks the package prefix", e)
		}
	}
	if errors.Is(ErrMediaRange, ErrThreshold) {
		t.Error("ErrMediaRange matches ErrThreshold")
	}
	if got := (&MediaError{Code: MediaErrDecode}).Error(); got != "onerender: media: decode error" {
		t.Errorf("MediaError text %q", got)
	}
}

type noFullscreenHost struct{}

func (noFullscreenHost) CanPlayType(string) CanPlay { return CanPlayMaybe }
func (noFullscreenHost) Open(MediaRequest) (MediaPlayer, error) {
	return nil, ErrMediaNotSupported
}

type fullscreenHost struct {
	noFullscreenHost
	calls []bool
}

func (h *fullscreenHost) SetFullscreen(_ NodeID, enter bool) { h.calls = append(h.calls, enter) }

func TestMediaElementFullscreenAndSeekChecks(t *testing.T) {
	p := newTestPage(t, `<body><video id=v src="a.mp4" controls></video>`, 400, 300)
	v := byID(t, p, "v")
	p.SetMediaHost(noFullscreenHost{})
	m := p.MediaElement(v)
	if err := m.RequestFullscreen(); !errors.Is(err, ErrMediaNotSupported) {
		t.Errorf("RequestFullscreen without host support = %v", err)
	}
	if err := m.ExitFullscreen(); !errors.Is(err, ErrMediaNotSupported) {
		t.Errorf("ExitFullscreen without host support = %v", err)
	}
	if err := m.RequestPictureInPicture(); !errors.Is(err, ErrMediaNotSupported) {
		t.Errorf("RequestPictureInPicture without host support = %v", err)
	}
	h := &fullscreenHost{}
	p.SetMediaHost(h)
	m = p.MediaElement(v)
	if err := m.RequestFullscreen(); err != nil {
		t.Fatal(err)
	}
	if err := m.ExitFullscreen(); err != nil {
		t.Fatal(err)
	}
	if len(h.calls) != 2 || !h.calls[0] || h.calls[1] {
		t.Errorf("host calls %v, want [true false]", h.calls)
	}
	if err := m.SetCurrentTime(math.NaN()); !errors.Is(err, ErrMediaRange) {
		t.Errorf("SetCurrentTime(NaN) = %v", err)
	}
	if err := m.SetCurrentTime(-3); err != nil || m.CurrentTime() != 0 {
		t.Errorf("SetCurrentTime(-3) = %v, time %v", err, m.CurrentTime())
	}
}

func TestLimitsBoundWatchesAndTransferFiles(t *testing.T) {
	p := NewPage(Options{Width: 100, Height: 100, Fonts: loadTestFonts(t), Limits: Limits{MaxMediaWatches: 2, MaxDataTransferFiles: 3}})
	if err := p.LoadDocument(parseHTML(t, `<body>x`)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := p.MatchMedia("(min-width: 10px)"); err != nil {
			t.Fatalf("watch %d: %v", i, err)
		}
	}
	w, err := p.MatchMedia("(min-width: 10px)")
	if !errors.Is(err, ErrLimit) || w == nil || w.Matches() {
		t.Errorf("third watch: %v, %v", w, err)
	}
	d := p.NewDataTransfer()
	for i := 0; i < 3; i++ {
		if err := d.AddFile(File{Name: "f"}); err != nil {
			t.Fatalf("file %d: %v", i, err)
		}
	}
	if err := d.AddFile(File{Name: "f"}); !errors.Is(err, ErrLimit) || len(d.Files()) != 3 {
		t.Errorf("fourth file: %v, %d kept", err, len(d.Files()))
	}
	if l := DefaultLimits(); l.MaxMediaWatches != 4096 || l.MaxDataTransferFiles != 4096 {
		t.Errorf("defaults %d %d", l.MaxMediaWatches, l.MaxDataTransferFiles)
	}
}

func TestDataTransferEffectsAreGuarded(t *testing.T) {
	d := NewDataTransfer()
	if d.DropEffect() != "none" || d.EffectAllowed() != "uninitialized" {
		t.Fatalf("new store: %q %q", d.DropEffect(), d.EffectAllowed())
	}
	d.SetDropEffect("bogus")
	d.SetEffectAllowed("bogus")
	d.SetDropEffect("copy")
	d.SetEffectAllowed("copyMove")
	if d.DropEffect() != "copy" || d.EffectAllowed() != "copyMove" {
		t.Errorf("after sets: %q %q", d.DropEffect(), d.EffectAllowed())
	}
	ro := d.view(dtReadOnly)
	ro.SetEffectAllowed("all")
	if ro.EffectAllowed() != "copyMove" {
		t.Errorf("a read-only store changed its allowed effect to %q", ro.EffectAllowed())
	}
	var nilDT *DataTransfer
	if nilDT.DropEffect() != "none" || nilDT.EffectAllowed() != "uninitialized" {
		t.Error("nil store getters")
	}
}

func TestClipboardEventsUseDataTransfer(t *testing.T) {
	p := newTestPage(t, `<body><input id=i value=abc>`, 200, 60)
	id := byID(t, p, "i")
	var got *DataTransfer
	p.AddEventListener(id, EventCopy, func(e *Event) { got = e.DataTransfer }, ListenerOptions{})
	p.Focus(id, FocusOptions{})
	p.SelectAll()
	p.Copy()
	if got == nil {
		t.Fatal("copy event carries no DataTransfer")
	}
}
