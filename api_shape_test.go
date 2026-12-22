package onerender

import (
	"errors"
	"io"
	"math"
	"strings"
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

func TestHostAnswersReportWhetherTheyApplied(t *testing.T) {
	p := newTestPage(t, `<body><input id=c type=color><input id=f type=file><input id=t type=text><input id=d type=color disabled><dialog id=dlg>x</dialog><div id=plain popover>y</div><div id=div></div>`, 400, 300)
	c, f, txt, dis := byID(t, p, "c"), byID(t, p, "f"), byID(t, p, "t"), byID(t, p, "d")
	if !p.ChooseColor(c, "#123456") || !p.InputColor(c, "#654321") {
		t.Error("colour input refused a colour")
	}
	if p.ChooseColor(txt, "#fff") || p.InputColor(dis, "#fff") || p.ChooseColor(dis, "#fff") {
		t.Error("colour answer applied to a text or disabled input")
	}
	if !p.SetFiles(f, []File{{Name: "a"}}) || p.SetFiles(txt, nil) {
		t.Error("SetFiles result")
	}
	if !p.CancelFileChooser(f) || p.CancelFileChooser(txt) {
		t.Error("CancelFileChooser result")
	}
	if p.ClosePicker() {
		t.Error("ClosePicker reported a picker with none open")
	}
	div := byID(t, p, "div")
	for name, err := range map[string]error{
		"CloseDialog":            p.CloseDialog(div),
		"CloseDialogWith":        p.CloseDialogWith(div, "x"),
		"CloseModal":             p.CloseModal(div),
		"RequestCloseDialog":     p.RequestCloseDialog(div),
		"RequestCloseDialogWith": p.RequestCloseDialogWith(div, "x"),
	} {
		if !errors.Is(err, ErrNotDialog) || !errors.Is(err, ErrBadNode) || !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%s on a div = %v", name, err)
		}
	}
	dlg := byID(t, p, "dlg")
	if err := p.CloseDialog(dlg); err != nil {
		t.Errorf("closing a closed dialog = %v", err)
	}
	if err := p.ShowModal(dlg); err != nil {
		t.Fatal(err)
	}
	if err := p.CloseDialogWith(dlg, "done"); err != nil {
		t.Fatal(err)
	}
	if err := p.ShowPopover(div); !errors.Is(err, ErrNotPopover) {
		t.Errorf("ShowPopover on a div = %v", err)
	}
}

func TestFormDataHasSetDeleteAll(t *testing.T) {
	var f FormData
	f.Append("a", "1")
	f.Append("b", "2")
	f.Append("a", "3")
	if !f.Has("a") || f.Has("z") {
		t.Error("Has")
	}
	f.Set("a", "9")
	var got []string
	for n, v := range f.All() {
		got = append(got, n+"="+v.Value)
	}
	if strings.Join(got, ",") != "a=9,b=2" {
		t.Errorf("after Set: %v", got)
	}
	f.Set("c", "4")
	f.SetFile("b", File{Name: "x.txt", Data: []byte("hi")})
	f.Delete("a")
	got = nil
	for n, v := range f.All() {
		if v.File != nil {
			got = append(got, n+":"+v.File.Name)
		} else {
			got = append(got, n+"="+v.Value)
		}
	}
	if strings.Join(got, ",") != "b:x.txt,c=4" || f.Len() != 2 {
		t.Errorf("after SetFile and Delete: %v", got)
	}
	for range f.All() {
		break
	}
}

func TestFileReaderPrefersOpen(t *testing.T) {
	read := func(f File) string {
		r, err := f.Reader()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		b, _ := io.ReadAll(r)
		return string(b)
	}
	if got := read(File{Data: []byte("data")}); got != "data" {
		t.Errorf("Data reader gave %q", got)
	}
	if got := read(File{}); got != "" {
		t.Errorf("empty file gave %q", got)
	}
	open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("lazy")), nil }
	if got := read(File{Data: []byte("data"), Open: open}); got != "lazy" {
		t.Errorf("Open did not win: %q", got)
	}
	failing := File{Open: func() (io.ReadCloser, error) { return nil, errors.New("gone") }}
	if _, err := failing.Reader(); err == nil {
		t.Error("Open error was lost")
	}
}
