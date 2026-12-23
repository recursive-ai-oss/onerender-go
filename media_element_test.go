package onerender

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
)

// fakeMedia is a host for tests: it records what the page asks of it.
type fakeMedia struct {
	players []*fakePlayer
	no      map[string]bool // types the host cannot play
	decline map[string]bool // addresses Open refuses
	pip     bool
	rate    bool
}

type fakePlayer struct {
	req   MediaRequest
	calls []string
	vol   float64
	muted bool
	rate  float64
	seek  float64
}

func (h *fakeMedia) CanPlayType(t string) CanPlay {
	if h.no[t] {
		return CanPlayNo
	}
	return CanPlayProbably
}

func (h *fakeMedia) Open(r MediaRequest) (MediaPlayer, error) {
	if h.decline[r.URL] {
		return nil, ErrMediaRange
	}
	pl := &fakePlayer{req: r, vol: r.Volume, muted: r.Muted, rate: r.Rate}
	h.players = append(h.players, pl)
	return pl, nil
}

func (h *fakeMedia) MediaMenuFeatures() MediaMenuFeatures {
	var f MediaMenuFeatures
	if h.rate {
		f |= MediaMenuPlaybackRate
	}
	if h.pip {
		f |= MediaMenuPictureInPicture
	}
	return f
}

func (p *fakePlayer) Play()                     { p.calls = append(p.calls, "play") }
func (p *fakePlayer) Pause()                    { p.calls = append(p.calls, "pause") }
func (p *fakePlayer) Seek(s float64)            { p.calls = append(p.calls, "seek"); p.seek = s }
func (p *fakePlayer) SetVolume(v float64)       { p.calls = append(p.calls, "volume"); p.vol = v }
func (p *fakePlayer) SetMuted(m bool)           { p.calls = append(p.calls, "muted"); p.muted = m }
func (p *fakePlayer) SetPlaybackRate(r float64) { p.calls = append(p.calls, "rate"); p.rate = r }
func (p *fakePlayer) Close()                    { p.calls = append(p.calls, "close") }

var mediaEvents = []string{"loadstart", "durationchange", "loadedmetadata", "loadeddata", "canplay", "canplaythrough", "play", "playing", "pause", "waiting", "seeking", "seeked", "timeupdate", "volumechange", "ratechange", "ended", "error", "emptied", "abort", "stalled", "progress"}

// record listens for the media events on a node and returns the log.
func recordMedia(p *Page, id NodeID) *[]string {
	var log []string
	for _, e := range mediaEvents {
		e := e
		p.AddEventListener(id, e, func(ev *Event) {
			if ev.Bubbles || ev.Cancelable {
				log = append(log, "!"+e)
				return
			}
			log = append(log, e)
		}, ListenerOptions{})
	}
	return &log
}

func eq(got *[]string, want string) bool { return strings.Join(*got, " ") == want }

func mediaElPage(t testing.TB, body string, h *fakeMedia) (*Page, NodeID) {
	t.Helper()
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans">`+body, 800, 600)
	if h != nil {
		p.SetMediaHost(h)
	}
	return p, byID(t, p, "m")
}

func TestMediaSizes(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><video id=v></video><audio id=a controls></audio><audio id=n></audio>`, 800, 600)
	if r := rectOf(t, p, "v"); r.W != 300 || r.H != 150 {
		t.Fatalf("video %v", r)
	}
	if r := rectOf(t, p, "a"); r.W != 300 || r.H != 54 {
		t.Fatalf("audio with controls %v", r)
	}
	if _, ok := p.BoundingClientRect(byID(t, p, "n")); ok {
		t.Fatal("audio without controls has a box")
	}
}

func TestMediaLoadAndEvents(t *testing.T) {
	h := &fakeMedia{}
	p, id := mediaElPage(t, `<video id=m src="a.mp4" style="display:block"></video>`, h)
	log := recordMedia(p, id)
	m := p.MediaElement(id)
	if m == nil || len(h.players) != 1 {
		t.Fatalf("no player: %v", h.players)
	}
	pl := h.players[0]
	if pl.req.URL != "a.mp4" || pl.req.Volume != 1 || pl.req.Rate != 1 {
		t.Fatalf("request %+v", pl.req)
	}
	s := pl.req.Sink
	if m.NetworkState() != MediaNetworkLoading {
		t.Fatalf("network %v", m.NetworkState())
	}
	s.MetadataLoaded(10, 640, 360)
	p.Layout()
	if r := rectOf(t, p, "m"); r.W != 640 || r.H != 360 {
		t.Fatalf("video after metadata %v", r)
	}
	s.ReadyStateChanged(MediaHaveCurrentData)
	s.ReadyStateChanged(MediaHaveEnoughData)
	if err := m.Play(); err != nil {
		t.Fatal(err)
	}
	s.TimeUpdated(1)
	m.SetCurrentTime(5)
	s.Seeked()
	if err := m.SetVolume(0.5); err != nil {
		t.Fatal(err)
	}
	m.SetMuted(true)
	if err := m.SetPlaybackRate(2); err != nil {
		t.Fatal(err)
	}
	m.Pause()
	s.Ended()
	want := "durationchange loadedmetadata loadeddata canplay canplaythrough play playing timeupdate seeking timeupdate seeked volumechange volumechange ratechange"
	got := strings.Join(*log, " ")
	if !strings.HasPrefix(got, want) {
		t.Fatalf("events\n got %s\nwant %s…", got, want)
	}
	if tail := strings.TrimPrefix(got, want); tail != " timeupdate pause timeupdate ended" {
		t.Fatalf("tail %q", tail)
	}
	if !m.Ended() || !m.Paused() || m.CurrentTime() != 10 {
		t.Fatalf("ended=%v paused=%v t=%v", m.Ended(), m.Paused(), m.CurrentTime())
	}
	if pl.vol != 0.5 || !pl.muted || pl.rate != 2 || pl.seek != 5 {
		t.Fatalf("player %+v", pl)
	}
	if m.SetVolume(2) == nil || m.SetPlaybackRate(0) == nil {
		t.Fatal("out of range accepted")
	}
}

func TestMediaTimeupdateThrottle(t *testing.T) {
	h := &fakeMedia{}
	p, id := mediaElPage(t, `<audio id=m src=a.mp3 controls></audio>`, h)
	m := p.MediaElement(id)
	log := recordMedia(p, id)
	s := h.players[0].req.Sink
	s.MetadataLoaded(100, 0, 0)
	s.ReadyStateChanged(MediaHaveEnoughData)
	_ = m.Play()
	*log = nil
	for i := 1; i <= 10; i++ {
		s.TimeUpdated(float64(i) * 0.05)
		p.Advance(50)
	}
	n := 0
	for _, e := range *log {
		if e == "timeupdate" {
			n++
		}
	}
	// the first update, then one 250 ms of page time later.
	if n != 2 {
		t.Fatalf("timeupdate %d times: %v", n, *log)
	}
}

func TestMediaSourceSelection(t *testing.T) {
	h := &fakeMedia{no: map[string]bool{"video/x-nope": true}, decline: map[string]bool{"b.mp4": true}}
	p, id := mediaElPage(t, `<video id=m><source id=s1 src=a.nope type="video/x-nope"><source id=s2 src=b.mp4><source id=s3 src=c.mp4></video>`, nil)
	var errs []string
	for _, s := range []string{"s1", "s2", "s3"} {
		sid := byID(t, p, s)
		s := s
		p.AddEventListener(sid, "error", func(*Event) { errs = append(errs, s) }, ListenerOptions{})
	}
	p.SetMediaHost(h)
	m := p.MediaElement(id)
	if len(h.players) != 1 || h.players[0].req.URL != "c.mp4" || m.CurrentSrc() != "c.mp4" {
		t.Fatalf("players %v src %q", len(h.players), m.CurrentSrc())
	}
	if strings.Join(errs, ",") != "s1,s2" {
		t.Fatalf("source errors %v", errs)
	}
}

func TestMediaDeclinedSource(t *testing.T) {
	h := &fakeMedia{decline: map[string]bool{"a.mp4": true}}
	p, id := mediaElPage(t, `<video id=m src=a.mp4></video>`, nil)
	log := recordMedia(p, id)
	p.SetMediaHost(h)
	m := p.MediaElement(id)
	if m.NetworkState() != MediaNetworkNoSource || m.Error() == nil || m.Error().Code != MediaErrSrcNotSupported {
		t.Fatalf("state %v err %v", m.NetworkState(), m.Error())
	}
	if !eq(log, "loadstart error") {
		t.Fatalf("events %v", *log)
	}
	if m.Play() == nil {
		t.Fatal("play on a failed element succeeded")
	}
}

func TestMediaSrcChangeReloads(t *testing.T) {
	h := &fakeMedia{}
	p, id := mediaElPage(t, `<video id=m src=a.mp4></video>`, h)
	m := p.MediaElement(id)
	first := h.players[0]
	first.req.Sink.MetadataLoaded(5, 10, 10)
	log := recordMedia(p, id)
	p.Tree().SetAttr(id, "src", "b.mp4")
	p.Layout()
	if len(h.players) != 2 || h.players[1].req.URL != "b.mp4" {
		t.Fatalf("players %d", len(h.players))
	}
	if first.calls[len(first.calls)-1] != "close" {
		t.Fatalf("old player not closed: %v", first.calls)
	}
	if !eq(log, "abort emptied loadstart") {
		t.Fatalf("events %v", *log)
	}
	// A dead sink does nothing.
	first.req.Sink.TimeUpdated(3)
	if m.CurrentTime() != 0 {
		t.Fatal("old sink moved the time")
	}
}

func TestMediaRemovalClosesPlayer(t *testing.T) {
	h := &fakeMedia{}
	p, id := mediaElPage(t, `<div id=d><video id=m src=a.mp4></video></div>`, h)
	p.MediaElement(id)
	p.Tree().Remove(byID(t, p, "d"))
	p.Layout()
	if c := h.players[0].calls; len(c) == 0 || c[len(c)-1] != "close" {
		t.Fatalf("calls %v", c)
	}
	if p.MediaElement(id) != nil {
		t.Fatal("removed element still has media")
	}
}

func TestMediaAutoplay(t *testing.T) {
	h := &fakeMedia{}
	p, id := mediaElPage(t, `<video id=m src=a.mp4 autoplay muted loop></video>`, h)
	m := p.MediaElement(id)
	log := recordMedia(p, id)
	pl := h.players[0]
	if !pl.req.Muted || !pl.req.Loop || !pl.req.Autoplay {
		t.Fatalf("request %+v", pl.req)
	}
	pl.req.Sink.MetadataLoaded(3, 1, 1)
	pl.req.Sink.ReadyStateChanged(MediaHaveEnoughData)
	if m.Paused() || pl.calls[len(pl.calls)-1] != "play" {
		t.Fatalf("not playing: %v", pl.calls)
	}
	if !strings.Contains(strings.Join(*log, " "), "canplay play playing") {
		t.Fatalf("events %v", *log)
	}
	// a loop seeks to the start instead of ending
	*log = nil
	pl.req.Sink.Ended()
	if strings.Contains(strings.Join(*log, " "), "ended") || pl.seek != 0 {
		t.Fatalf("loop ended: %v", *log)
	}
}

func TestMediaWaitingAndStalled(t *testing.T) {
	h := &fakeMedia{}
	p, id := mediaElPage(t, `<video id=m src=a.mp4></video>`, h)
	m := p.MediaElement(id)
	s := h.players[0].req.Sink
	s.MetadataLoaded(10, 1, 1)
	s.ReadyStateChanged(MediaHaveEnoughData)
	_ = m.Play()
	log := recordMedia(p, id)
	s.ReadyStateChanged(MediaHaveCurrentData)
	if !m.IsBuffering() || m.IsPlaying() || !eq(log, "timeupdate waiting") {
		t.Fatalf("buffering=%v events %v", m.IsBuffering(), *log)
	}
	s.Stalled()
	if !m.IsStalled() {
		t.Fatal("not stalled")
	}
	s.ReadyStateChanged(MediaHaveFutureData)
	if m.IsBuffering() || m.IsStalled() || !m.IsPlaying() {
		t.Fatal("did not recover")
	}
}

func TestMediaPendingSeek(t *testing.T) {
	h := &fakeMedia{}
	p, id := mediaElPage(t, `<video id=m src=a.mp4></video>`, h)
	m := p.MediaElement(id)
	m.SetCurrentTime(4)
	s := h.players[0].req.Sink
	s.MetadataLoaded(10, 1, 1)
	if h.players[0].seek != 4 || !m.Seeking() {
		t.Fatalf("seek %v seeking %v", h.players[0].seek, m.Seeking())
	}
	s.Seeked()
	m.SetCurrentTime(99)
	if h.players[0].seek != 10 {
		t.Fatalf("seek past the end clamps: %v", h.players[0].seek)
	}
}

func frame(w, h int, c color.NRGBA) image.Image {
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return im
}

func TestMediaFramePatch(t *testing.T) {
	h := &fakeMedia{}
	p, _ := mediaElPage(t, `<video id=m src=a.mp4 style="display:block;width:200px;height:100px;object-fit:fill"></video>`, h)
	s := h.players[0].req.Sink
	s.MetadataLoaded(10, 4, 2)
	s.FrameReady(MediaFrame{Image: frame(4, 2, color.NRGBA{255, 0, 0, 255}), Handle: 7})
	var l DisplayList
	if err := p.Paint(&l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var d DamageRegion
	if p.PatchMedia(&l, &d) {
		t.Fatal("patch wants a paint after a paint")
	}
	if ch := p.Advance(0); ch != ChangeNone {
		t.Fatalf("change %v", ch)
	}
	layouts := p.LayoutCount()
	s.FrameReady(MediaFrame{Image: frame(4, 2, color.NRGBA{0, 255, 0, 255}), Handle: 7})
	if ch := p.Advance(0); ch != ChangePatch {
		t.Fatalf("new frame reports %v, want patch", ch)
	}
	d.Clear()
	if p.PatchMedia(&l, &d) {
		t.Fatal("a frame of the same size needs a paint")
	}
	if d.Empty() {
		t.Fatal("no damage")
	}
	p.Layout()
	if p.LayoutCount() != layouts {
		t.Fatal("a new frame laid out again")
	}
	// the pixels behind the handle are the new frame
	var h0 ImageHandle
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemImage {
			h0 = l.ImageOf(i).Image
		}
	}
	w, hh, px, ok := p.ImagePixels(h0)
	if !ok || w != 4 || hh != 2 || px[1] != 255 || px[0] != 0 {
		t.Fatalf("pixels %d %d %v %v", w, hh, ok, px[:4])
	}
	if hv, ok := p.HostImage(h0); !ok || hv != 7 {
		t.Fatalf("host handle %v %v", hv, ok)
	}
	// a frame of another size lays out again
	s.FrameReady(MediaFrame{Image: frame(8, 8, color.NRGBA{0, 0, 255, 255})})
	if ch := p.Advance(0); ch != ChangeRelayout {
		t.Fatalf("resized frame reports %v", ch)
	}
}

// pointer helpers

func click(p *Page, x, y float64) {
	p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
}

func TestMediaControlsPointer(t *testing.T) {
	h := &fakeMedia{rate: true, pip: true}
	p, id := mediaElPage(t, `<video id=m src=a.mp4 controls style="display:block;width:700px;height:200px"></video>`, h)
	m := p.MediaElement(id)
	s := h.players[0].req.Sink
	s.MetadataLoaded(100, 700, 200)
	s.ReadyStateChanged(MediaHaveEnoughData)
	log := recordMedia(p, id)
	// play button: first 48 px of the bar at the bottom
	click(p, 24, 152)
	if m.Paused() || !eq(log, "play playing") {
		t.Fatalf("paused=%v events %v", m.Paused(), *log)
	}
	// the picture toggles playback on a click
	*log = nil
	click(p, 200, 60)
	if !m.Paused() || !eq(log, "timeupdate pause") {
		t.Fatalf("surface click: paused=%v events %v", m.Paused(), *log)
	}
	// mute button: third from the right
	*log = nil
	click(p, 700-48*3+24, 152)
	if !m.Muted() || !eq(log, "volumechange") {
		t.Fatalf("mute: %v %v", m.Muted(), *log)
	}
	// timeline
	g := m.geo(Rect{0, 0, 700, 200}, false)
	x := g.track.X + g.track.W/4
	click(p, x, 178)
	if h.players[0].seek < 24 || h.players[0].seek > 26 {
		t.Fatalf("timeline seek %v", h.players[0].seek)
	}
	// overflow menu: open, pick the speed list, then 1.5
	click(p, 700-24, 152)
	if m.ui.menu != 1 {
		t.Fatal("menu closed")
	}
	panel, _, _, _ := p.menuGeo(m)
	click(p, panel.X+10, panel.Y+10)
	if m.ui.menu != 2 {
		t.Fatal("speed list closed")
	}
	panel, rows, first, _ := p.menuGeo(m)
	if rows+first < 9 && rows < 3 {
		t.Fatalf("rows %d", rows)
	}
	// rows: header, .25 .5 .75 Normal 1.25 1.5 ...; find 1.5 (row 7)
	row := 6
	if row-first >= rows {
		m.ui.scroll = row
		panel, _, first, _ = p.menuGeo(m)
	}
	click(p, panel.X+10, panel.Y+float64(row+1-first)*mediaMenuRowH-10)
	if m.PlaybackRate() != 1.5 || m.ui.menu != 0 {
		t.Fatalf("rate %v menu %v", m.PlaybackRate(), m.ui.menu)
	}
	// a press outside closes the menu and does nothing else
	click(p, 700-24, 152)
	n := len(h.players[0].calls)
	click(p, 200, 60)
	if m.ui.menu != 0 || len(h.players[0].calls) != n {
		t.Fatalf("outside press: menu %d calls %v", m.ui.menu, h.players[0].calls[n:])
	}
}

func TestMediaControlsKeyboard(t *testing.T) {
	h := &fakeMedia{rate: true}
	p, id := mediaElPage(t, `<input id=a><video id=m src=a.mp4 controls style="display:block;width:400px;height:200px"></video><input id=b>`, h)
	m := p.MediaElement(id)
	s := h.players[0].req.Sink
	s.MetadataLoaded(100, 400, 200)
	s.ReadyStateChanged(MediaHaveEnoughData)
	p.Focus(byID(t, p, "a"), FocusOptions{FromKeyboard: true})
	key := func(k string) { p.KeyDown(KeyInput{Key: k}); p.KeyUp(KeyInput{Key: k}) }
	key("Tab")
	if p.Focused() != id || m.ui.focus != mpNone {
		t.Fatalf("focus %v part %v", p.Focused(), m.ui.focus)
	}
	var order []mediaPartKind
	for i := 0; i < 6; i++ {
		key("Tab")
		order = append(order, m.ui.focus)
	}
	want := []mediaPartKind{mpPlay, mpVolume, mpMute, mpFullscreen, mpOverflow, mpTimeline}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("tab order %v", order)
		}
	}
	key("Tab")
	if p.Focused() != byID(t, p, "b") {
		t.Fatalf("tab left to %v", p.Focused())
	}
	key("Tab") // wraps to the document start or beyond; return to the video
	p.Focus(id, FocusOptions{FromKeyboard: true})
	key(" ")
	if m.Paused() {
		t.Fatal("space did not play")
	}
	key("ArrowRight")
	if h.players[0].seek != 5 {
		t.Fatalf("arrow seek %v", h.players[0].seek)
	}
	key("m")
	if !m.Muted() {
		t.Fatal("m did not mute")
	}
	// menu by keyboard: focus overflow, Enter, Down, Enter -> speed list
	for m.ui.focus != mpOverflow {
		key("Tab")
	}
	key("Enter")
	if m.ui.menu != 1 {
		t.Fatalf("menu %d", m.ui.menu)
	}
	key("ArrowDown")
	key("Enter")
	if m.ui.menu != 2 {
		t.Fatalf("menu %d", m.ui.menu)
	}
	key("ArrowLeft")
	if m.ui.menu != 1 {
		t.Fatal("left did not leave the speed list")
	}
	key("Escape")
	if m.ui.menu != 0 {
		t.Fatal("escape")
	}
}

func TestMediaControlsAccessibility(t *testing.T) {
	h := &fakeMedia{}
	p, id := mediaElPage(t, `<audio id=m src=a.mp3 controls></audio>`, h)
	cs := p.MediaControls(id)
	var names []string
	for _, c := range cs {
		names = append(names, c.Name)
	}
	got := strings.Join(names, ",")
	if got != "play,volume,mute,show more media controls,audio time scrubber" {
		t.Fatalf("controls %s", got)
	}
	m := p.MediaElement(id)
	h.players[0].req.Sink.MetadataLoaded(60, 0, 0)
	h.players[0].req.Sink.ReadyStateChanged(MediaHaveEnoughData)
	if !p.PerformMediaControl(id, "play", 0) || m.Paused() {
		t.Fatal("play control")
	}
	if !p.PerformMediaControl(id, "audio time scrubber", 30) || h.players[0].seek != 30 {
		t.Fatal("scrubber")
	}
	if p.PerformMediaControl(id, "nothing", 0) {
		t.Fatal("unknown control accepted")
	}
}

func TestMediaNarrowDropsParts(t *testing.T) {
	m := &MediaElement{}
	m.reset()
	for _, c := range []struct {
		w    float64
		part mediaPartKind
		has  bool
	}{{289, mpTime, true}, {239, mpTime, false}, {199, mpFullscreen, false}, {200, mpFullscreen, true}, {169, mpMute, false}, {129, mpPlay, false}, {130, mpPlay, true}} {
		g := m.geo(Rect{0, 0, c.w, 200}, false)
		if g.has[c.part] != c.has && !(c.part == mpTime) {
			t.Errorf("w=%v part %d has %v", c.w, c.part, g.has[c.part])
		}
	}
	if g := m.geo(Rect{0, 0, 289, 200}, false); strings.Contains(g.text, "/") {
		t.Fatalf("289 px shows the duration: %q", g.text)
	}
	if g := m.geo(Rect{0, 0, 239, 200}, false); g.text != "" {
		t.Fatalf("239 px shows the time: %q", g.text)
	}
}

func TestMediaTimeText(t *testing.T) {
	for _, c := range []struct {
		s    float64
		want string
	}{{0, "0:00"}, {3.9, "0:03"}, {65, "1:05"}, {3725, "1:02:05"}, {-1, "0:00"}} {
		if got := mediaTimeText(c.s); got != c.want {
			t.Errorf("%v: %q, want %q", c.s, got, c.want)
		}
	}
}

// Selectors 4 section 11.3: the media pseudo-classes follow the element's
// playback state, and the page restyles when it changes.
func TestMediaPseudoClasses(t *testing.T) {
	h := &fakeMedia{}
	p, id := mediaElPage(t, `<style>video{display:block;height:20px;width:100px}
video:paused{width:110px}video:playing{width:120px}video:muted{height:30px}
video:buffering{height:40px}video:seeking{height:50px}video:volume-locked{height:60px}</style>
<video id=m src=a.mp4></video>`, h)
	m := p.MediaElement(id)
	sink := h.players[0].req.Sink
	check := func(step string, w, hgt float64) {
		t.Helper()
		p.Layout()
		if r := rectOf(t, p, "m"); r.W != w || r.H != hgt {
			t.Fatalf("%s: %v, want %vx%v", step, r, w, hgt)
		}
	}
	check("start", 110, 20)
	sink.ReadyStateChanged(MediaHaveEnoughData)
	_ = m.Play()
	check("playing", 120, 20)
	m.SetMuted(true)
	check("muted", 120, 30)
	m.SetMuted(false)
	m.SetCurrentTime(3)
	check("seeking", 120, 50)
	sink.Seeked()
	sink.ReadyStateChanged(MediaHaveCurrentData)
	check("buffering", 100, 40)
	m.Pause()
	sink.ReadyStateChanged(MediaHaveEnoughData)
	check("paused", 110, 20)
}

// An audio element's timeline is its second stop; a video's is its last.
func TestMediaAudioTabOrder(t *testing.T) {
	h := &fakeMedia{rate: true}
	p, id := mediaElPage(t, `<input id=a><audio id=m src=a.mp3 controls style="width:400px"></audio>`, h)
	m := p.MediaElement(id)
	s := h.players[0].req.Sink
	s.MetadataLoaded(100, 0, 0)
	s.ReadyStateChanged(MediaHaveEnoughData)
	p.Focus(byID(t, p, "a"), FocusOptions{FromKeyboard: true})
	key := func(k string) { p.KeyDown(KeyInput{Key: k}); p.KeyUp(KeyInput{Key: k}) }
	key("Tab")
	var order []mediaPartKind
	for i := 0; i < 4; i++ {
		key("Tab")
		order = append(order, m.ui.focus)
	}
	want := []mediaPartKind{mpPlay, mpTimeline, mpVolume, mpMute}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("audio tab order %v, want %v", order, want)
		}
	}
}

// The parts of an audio element's pill, by width and by whether the duration
// is known.
func TestMediaNarrowAudio(t *testing.T) {
	m := &MediaElement{audio: true}
	m.reset()
	m.audio = true
	text := func(w float64) string { return m.geo(Rect{0, 0, w, 54}, false).text }
	for _, c := range []struct {
		duration, w float64
		text        string
		volume      bool
	}{
		{math.NaN(), 212, "0:00 / 0:00", true}, {math.NaN(), 200, "0:00", true}, {math.NaN(), 174, "", true}, {math.NaN(), 142, "", false},
		{45, 180, "0:00 / 0:45", true}, {45, 178, "0:00", true}, {45, 142, "", true}, {45, 126, "", false},
	} {
		m.duration = c.duration
		g := m.geo(Rect{0, 0, c.w, 54}, false)
		if text(c.w) != c.text || g.has[mpMute] != c.volume {
			t.Errorf("duration %v width %v: text %q volume %v", c.duration, c.w, g.text, g.has[mpMute])
		}
	}
	// A known duration keeps a short track however narrow the pill, and the
	// buttons after it run past the end.
	m.duration = 45
	g := m.geo(Rect{0, 0, 200, 54}, false)
	if g.track.W != 12 || g.rect[mpOverflow].X+g.rect[mpOverflow].W <= 200 {
		t.Errorf("at 200 px: track %v overflow %v", g.track, g.rect[mpOverflow])
	}
}
