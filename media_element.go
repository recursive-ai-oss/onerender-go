package onerender

import (
	"errors"
	"fmt"
	"image"
	"math"
)

// Media elements (HTML Standard sections 4.8.9 to 4.8.11, rendering section
// 15.4.1 and 15.5.4). The page owns the element: layout, the built-in
// controls, the events and the paint. The host owns loading, decoding, output
// and the clock, through the interfaces below. Nothing here decodes media or
// reads a clock: the host reports the playback position, and the page's own
// time (see [Page.SetTime] and [Page.Advance]) only throttles timeupdate.

// MediaReadyState is HTMLMediaElement.readyState (HTML Standard section
// 4.8.11.7).
type MediaReadyState uint8

// The ready states.
const (
	MediaHaveNothing MediaReadyState = iota
	MediaHaveMetadata
	MediaHaveCurrentData
	MediaHaveFutureData
	MediaHaveEnoughData
)

// MediaNetworkState is HTMLMediaElement.networkState (HTML Standard section
// 4.8.11.5).
type MediaNetworkState uint8

// The network states.
const (
	MediaNetworkEmpty MediaNetworkState = iota
	MediaNetworkIdle
	MediaNetworkLoading
	MediaNetworkNoSource
)

// MediaErrorCode is MediaError.code (HTML Standard section 4.8.11.6).
type MediaErrorCode uint8

// The error codes.
const (
	MediaErrAborted MediaErrorCode = 1 + iota
	MediaErrNetwork
	MediaErrDecode
	MediaErrSrcNotSupported
)

// MediaError is the error a media element reports: the host's failure to load
// or decode the resource. It satisfies the error interface.
type MediaError struct {
	Code    MediaErrorCode
	Message string
}

// Error returns the message, or the name of the code when there is none.
func (e *MediaError) Error() string {
	if e.Message != "" {
		return "onerender: media: " + e.Message
	}
	switch e.Code {
	case MediaErrAborted:
		return "onerender: media: aborted"
	case MediaErrNetwork:
		return "onerender: media: network error"
	case MediaErrDecode:
		return "onerender: media: decode error"
	case MediaErrSrcNotSupported:
		return "onerender: media: source not supported"
	}
	return "onerender: media: error"
}

// Errors the media element methods return for arguments the HTML Standard
// rejects with an exception.
var (
	// ErrMediaRange is returned for a volume outside 0 to 1, or a playback
	// rate that is not a finite positive number (IndexSizeError and
	// NotSupportedError in the standard).
	ErrMediaRange error = argError("onerender: media: value out of range")
	// ErrMediaNotSupported is returned when the host cannot do what a call
	// asks (full screen or picture in picture without the host interface).
	ErrMediaNotSupported = errors.New("onerender: media: not supported by the host")
)

// TimeRange is a span of the media timeline in seconds.
type TimeRange struct{ Start, End float64 }

// CanPlay is the answer to canPlayType (HTML Standard section 4.8.11.7): the
// zero value is "no".
type CanPlay uint8

// The canPlayType answers.
const (
	CanPlayNo CanPlay = iota
	CanPlayMaybe
	CanPlayProbably
)

// String returns the canPlayType string: "", "maybe" or "probably".
func (c CanPlay) String() string {
	switch c {
	case CanPlayMaybe:
		return "maybe"
	case CanPlayProbably:
		return "probably"
	}
	return ""
}

// MediaHost loads media for a page. Set one with [Page.SetMediaHost]. Every
// method is called on the goroutine that drives the page.
type MediaHost interface {
	// CanPlayType answers canPlayType and the type test of a source element.
	// The zero answer means the host cannot play the type.
	CanPlayType(mimeType string) CanPlay
	// Open starts loading the resource of a request and returns the player
	// that controls it, or an error (or a nil player) to decline: the element
	// then fails with MediaErrSrcNotSupported. The host reports progress
	// through the request's Sink, never from inside Open.
	Open(req MediaRequest) (MediaPlayer, error)
}

// MediaFullscreenHost is implemented by a host that can show an element
// full screen; the fullscreen button and [MediaElement.RequestFullscreen] call
// it. The host answers through [MediaSink.FullscreenChanged].
type MediaFullscreenHost interface {
	SetFullscreen(element NodeID, enter bool)
}

// MediaPictureInPictureHost is implemented by a host that can move a video to
// a floating window. A host that implements it is offered in the overflow
// menu of a video's controls, unless a [MediaMenuHost] says otherwise.
type MediaPictureInPictureHost interface {
	SetPictureInPicture(element NodeID, enter bool)
}

// MediaMenuFeatures says which optional entries the overflow menu of the controls
// offers.
type MediaMenuFeatures uint8

// The overflow menu features.
const (
	// MediaMenuPlaybackRate offers the playback speed list.
	MediaMenuPlaybackRate MediaMenuFeatures = 1 << iota
	// MediaMenuPictureInPicture offers picture in picture (video only).
	MediaMenuPictureInPicture
)

// MediaMenuHost lets a host choose the overflow menu entries. Without it
// the menu offers the playback speed, and picture in picture when the host
// implements [MediaPictureInPictureHost].
type MediaMenuHost interface {
	MediaMenuFeatures() MediaMenuFeatures
}

// MediaRequest is what a host gets to open: the resolved resource and the
// state the element starts with.
type MediaRequest struct {
	// Element is the video or audio element.
	Element NodeID
	// URL is the chosen resource, resolved against the document address: the
	// src attribute, or that of the first source element that passed its
	// type test.
	URL string
	// Type is the type attribute of the source element, or "".
	Type string
	// Audio is true for an audio element.
	Audio bool
	// Preload is the preload attribute: "none", "metadata" or "auto".
	Preload string
	// Volume (0 to 1), Muted, Rate and Loop are the element's state.
	Volume float64
	Muted  bool
	Rate   float64
	Loop   bool
	// Autoplay is the autoplay attribute.
	Autoplay bool
	// Sink receives the host's reports about this resource. It stops working
	// when the page closes the player.
	Sink *MediaSink
}

// MediaPlayer is the host's handle on one open resource. The page calls it on
// the goroutine that drives the page.
type MediaPlayer interface {
	// Play starts or resumes playback.
	Play()
	// Pause stops playback.
	Pause()
	// Seek moves to a time in seconds; the page has already clamped it to the
	// duration. The host calls [MediaSink.Seeked] when the new position is
	// reached.
	Seek(seconds float64)
	// SetVolume sets the volume (0 to 1); it is not multiplied by mute.
	SetVolume(v float64)
	// SetMuted mutes or unmutes.
	SetMuted(muted bool)
	// SetPlaybackRate sets the speed, 1 being normal.
	SetPlaybackRate(rate float64)
	// Close means the element dropped the resource (a new source, removal
	// from the document, or a new host). The sink stops working.
	Close()
}

// MediaFrame is one decoded video frame.
type MediaFrame struct {
	// Image is the picture, upright. A host that draws the display list
	// itself may leave it nil and give a Handle.
	Image image.Image
	// Handle is an opaque value the display list carries for the frame (the
	// Host field of the image item); zero means none.
	Handle uint64
	// Width and Height are the size in pixels when Image is nil.
	Width, Height int
}

// MediaSink is how a host reports about one open resource. Its methods are
// called on the goroutine that drives the page, never from inside
// [MediaHost.Open], and do nothing once the player is closed. They fire the
// events of the HTML Standard in its order.
type MediaSink struct {
	p *Page
	m *MediaElement
	// gen is the load the sink belongs to; a sink of an older load is dead.
	gen uint64
}

func (s *MediaSink) live() bool {
	return s != nil && s.m != nil && s.p != nil && s.m.gen == s.gen && !s.m.opening && s.m.player != nil
}

// MetadataLoaded reports the duration in seconds (NaN or +Inf for an unknown or
// endless stream) and the video size in pixels. It fires durationchange and
// loadedmetadata and makes the ready state at least HaveMetadata.
func (s *MediaSink) MetadataLoaded(duration float64, width, height int) {
	if !s.live() {
		return
	}
	s.m.gotMetadata(duration, width, height)
}

// ReadyStateChanged reports a new ready state; the events follow HTML Standard section
// 4.8.11.7: loadeddata, canplay, playing, canplaythrough, waiting.
func (s *MediaSink) ReadyStateChanged(state MediaReadyState) {
	if !s.live() {
		return
	}
	s.m.setReady(state)
}

// TimeUpdated reports the playback position in seconds. While playing, timeupdate
// fires at most every 250 ms of page time.
func (s *MediaSink) TimeUpdated(seconds float64) {
	if !s.live() {
		return
	}
	s.m.gotTime(seconds)
}

// Seeked reports that a [MediaPlayer.Seek] finished. It fires timeupdate and
// seeked.
func (s *MediaSink) Seeked() {
	if !s.live() {
		return
	}
	s.m.gotSeeked()
}

// BufferedChanged reports the ranges that can be played without loading; it fires
// progress.
func (s *MediaSink) BufferedChanged(ranges []TimeRange) {
	if !s.live() {
		return
	}
	s.m.buffered = append(s.m.buffered[:0], ranges...)
	s.m.fire("progress")
	s.m.touchUI()
}

// FrameReady reports the picture to show. A frame of the same size as the last
// one changes the pixels only: the display list is patched, not laid out
// again (see [Page.PatchMedia]).
func (s *MediaSink) FrameReady(f MediaFrame) {
	if !s.live() {
		return
	}
	s.m.gotFrame(f)
}

// Ended reports that playback reached the end. A looping element seeks to
// the start instead.
func (s *MediaSink) Ended() {
	if !s.live() {
		return
	}
	s.m.gotEnded()
}

// Failed reports an error after the resource was opened. It fires error.
func (s *MediaSink) Failed(code MediaErrorCode, message string) {
	if !s.live() {
		return
	}
	s.m.gotFailed(code, message)
}

// Stalled reports that data stopped arriving; new data or a seek clears it.
// It fires stalled and matches :stalled.
func (s *MediaSink) Stalled() {
	if !s.live() {
		return
	}
	if !s.m.stalled {
		s.m.stalled = true
		s.m.fire("stalled")
		s.m.stateChanged()
	}
}

// FullscreenChanged reports that the element entered or left full screen.
func (s *MediaSink) FullscreenChanged(on bool) {
	if !s.live() {
		return
	}
	if s.m.fullscreen != on {
		s.m.fullscreen = on
		s.m.touchUI()
	}
}

// PictureInPictureChanged reports that the video entered or left its floating
// window.
func (s *MediaSink) PictureInPictureChanged(on bool) {
	if !s.live() {
		return
	}
	if s.m.pip != on {
		s.m.pip = on
		s.m.touchUI()
	}
}

// MediaElement is a video or audio element of a page: the script-free form of
// the HTMLMediaElement interface. Get one with [Page.MediaElement]. Its methods act
// on the element as the interface's members do, and fire the same events in
// the standard's order. They must be called on the goroutine that drives the
// page.
type MediaElement struct {
	p     *Page
	id    NodeID
	audio bool

	// player is the open resource, nil when there is none; gen counts loads
	// so a sink of an earlier one goes quiet.
	player  MediaPlayer
	gen     uint64
	opening bool
	// loaded says a load was started for the current sources; key is the
	// source attributes it read.
	loaded bool
	key    string

	currentSrc string
	network    MediaNetworkState
	ready      MediaReadyState
	err        *MediaError

	duration      float64
	vw, vh        int
	curTime       float64
	pendingSeek   float64 // a seek asked for before the metadata, or -1
	paused        bool
	seeking       bool
	buffering     bool
	stalled       bool
	volumeLocked  bool
	hadData       bool // loadeddata fired for this load
	fullscreen    bool
	pip           bool
	muted         bool
	volume        float64
	rate          float64
	defaultRate   float64
	buffered      []TimeRange
	lastTimeFired float64 // page time of the last timeupdate, -1 for none
	// playedOut is set when the host reported the end of playback and no
	// seek or load has happened since.
	playedOut bool
	frame     mediaFrame
	ui        mediaUI
}

// mediaFrame is the video frame the element shows.
type mediaFrame struct {
	img     image.Image
	handle  uint64
	w, h    int
	gen     uint64 // counts frames
	painted uint64 // the frame the last paint or patch showed
	// page is the page's own image entry for the frame, 0 until painted
	page ImageHandle
}

// mediaState is what a page keeps for media.
type mediaState struct {
	host    MediaHost
	byID    map[NodeID]*MediaElement
	list    []*MediaElement // in creation order
	uiGen   uint64          // counts changes of what the controls show
	frameGn uint64          // counts new frames
	// painted* are the counters the last paint (or patch) saw.
	paintedUI, paintedFrame uint64
	// styleGen counts changes of the state style rules can match on.
	styleGen uint64
	// styleStale says the cascade has not seen the latest state yet.
	styleStale bool
}

func (p *Page) mediaOf() *mediaState {
	if p.media == nil {
		p.media = &mediaState{byID: map[NodeID]*MediaElement{}}
	}
	return p.media
}

// SetMediaHost sets the host that loads video and audio, or removes it with
// nil. Elements already in the page start loading at once; a previous host's
// players are closed and their elements load again. Without a host, media
// elements keep the network state NetworkEmpty: the poster or an empty box,
// disabled controls, nothing fails. A host that is done with a page calls
// SetMediaHost(nil) to close the players it opened.
func (p *Page) SetMediaHost(h MediaHost) {
	ms := p.mediaOf()
	if ms.host == h {
		return
	}
	for _, m := range ms.list {
		m.drop()
		m.reset()
		m.loaded = false
	}
	ms.host = h
	ms.uiGen++
	if h == nil {
		return
	}
	for i := 1; i < len(p.tree.nodes); i++ {
		if tag := p.tree.nodes[i].tag; tag == "video" || tag == "audio" {
			p.MediaElement(NodeID(i))
		}
	}
}

// MediaElement returns the media element behind a video or audio node, or nil for any
// other node. A new element starts loading when the page has a host.
func (p *Page) MediaElement(id NodeID) *MediaElement {
	t := p.tree
	if t == nil || !t.valid(id) || t.nodes[id].kind != NodeElement || t.nodes[id].removed || !p.attachedToRoot(id) {
		return nil
	}
	tag := t.nodes[id].tag
	if tag != "video" && tag != "audio" {
		return nil
	}
	ms := p.mediaOf()
	m := ms.byID[id]
	if m == nil {
		if len(ms.list) >= maxMediaElements {
			return nil
		}
		m = &MediaElement{p: p, id: id, audio: tag == "audio"}
		m.reset()
		m.muted = t.attrBool(id, "muted")
		ms.byID[id] = m
		ms.list = append(ms.list, m)
	}
	if !m.loaded && ms.host != nil && !p.inLayout {
		m.load()
	}
	return m
}

// maxMediaElements bounds the elements a page opens players for.
const maxMediaElements = 256

// reset puts the element in the state of a fresh load.
func (m *MediaElement) reset() {
	m.network, m.ready, m.err = MediaNetworkEmpty, MediaHaveNothing, nil
	m.currentSrc = ""
	m.duration = math.NaN()
	m.vw, m.vh = 0, 0
	m.curTime, m.pendingSeek = 0, -1
	m.paused, m.seeking, m.buffering, m.stalled, m.hadData = true, false, false, false, false
	m.buffered = m.buffered[:0]
	m.lastTimeFired = -1
	m.playedOut = false
	if !m.ui.volSet {
		m.volume = 1
	}
	if m.defaultRate == 0 {
		m.defaultRate = 1
	}
	m.rate = m.defaultRate
	m.ui.autoplayed = false
	m.frame.img, m.frame.handle, m.frame.w, m.frame.h = nil, 0, 0, 0
	m.frame.gen++
}

// drop closes the player and kills its sink.
func (m *MediaElement) drop() {
	m.gen++
	if m.player != nil {
		pl := m.player
		m.player = nil
		pl.Close()
	}
}

// fire dispatches a media event: it does not bubble and cannot be canceled
// (HTML Standard section 4.8.11.16).
func (m *MediaElement) fire(typ string) {
	m.fireOn(m.id, typ)
}

func (m *MediaElement) fireOn(target NodeID, typ string) {
	if !m.p.tree.valid(target) {
		return
	}
	m.p.dispatchTrusted(target, typ, false, false, nil)
}

// stateChanged records a change style rules and the controls can see.
func (m *MediaElement) stateChanged() {
	m.p.noteMediaState(m)
	m.touchUI()
}

// touchUI marks the controls to be painted again.
func (m *MediaElement) touchUI() { m.p.mediaOf().uiGen++ }

// Controls reports the controls attribute.
func (m *MediaElement) Controls() bool { return m.p.tree.attrBool(m.id, "controls") }

// Loop reports the loop attribute.
func (m *MediaElement) Loop() bool { return m.p.tree.attrBool(m.id, "loop") }

// Autoplay reports the autoplay attribute.
func (m *MediaElement) Autoplay() bool { return m.p.tree.attrBool(m.id, "autoplay") }

// Node returns the element's node.
func (m *MediaElement) Node() NodeID { return m.id }

// Paused reports whether playback is paused; it is true until play.
func (m *MediaElement) Paused() bool { return m.paused }

// Seeking reports whether a seek is under way.
func (m *MediaElement) Seeking() bool { return m.seeking }

// Ended reports whether playback reached the end of a resource that does not
// loop (HTML Standard section 4.8.11.8). It is true once the host has reported
// the end ([MediaSink.Ended]) and stays so until a seek or a load; setting
// CurrentTime to the end leaves it false, as browsers answer, and Play at the
// end starts again from the beginning.
func (m *MediaElement) Ended() bool {
	return m.playedOut && m.ready >= MediaHaveMetadata && !math.IsNaN(m.duration) && !m.Loop()
}

// IsPlaying reports whether the element is playing: not paused, not ended and
// not waiting for data. It is what :playing matches.
func (m *MediaElement) IsPlaying() bool {
	return !m.paused && !m.Ended() && !m.buffering && m.err == nil
}

// IsBuffering reports whether playback waits for data (:buffering).
func (m *MediaElement) IsBuffering() bool { return m.buffering }

// IsStalled reports whether the host said data stopped arriving (:stalled).
func (m *MediaElement) IsStalled() bool { return m.stalled }

// VolumeLocked reports whether the host cannot change the volume
// (:volume-locked).
func (m *MediaElement) VolumeLocked() bool { return m.volumeLocked }

// SetVolumeLocked tells the page that the host cannot change the volume, as
// on a device with hardware volume keys only. The volume slider then does
// nothing.
func (m *MediaElement) SetVolumeLocked(v bool) {
	if m.volumeLocked != v {
		m.volumeLocked = v
		m.stateChanged()
	}
}

// ReadyState returns the ready state.
func (m *MediaElement) ReadyState() MediaReadyState { return m.ready }

// NetworkState returns the network state.
func (m *MediaElement) NetworkState() MediaNetworkState { return m.network }

// Error returns the error of the last failed load or decode, or nil.
func (m *MediaElement) Error() *MediaError { return m.err }

// CurrentSrc returns the resolved address of the resource in use, or "".
func (m *MediaElement) CurrentSrc() string { return m.currentSrc }

// Duration returns the length in seconds: NaN while unknown.
func (m *MediaElement) Duration() float64 { return m.duration }

// CurrentTime returns the playback position in seconds.
func (m *MediaElement) CurrentTime() float64 { return m.curTime }

// Volume returns the volume, 0 to 1.
func (m *MediaElement) Volume() float64 { return m.volume }

// Muted reports whether the sound is off.
func (m *MediaElement) Muted() bool { return m.muted }

// PlaybackRate returns the speed, 1 being normal.
func (m *MediaElement) PlaybackRate() float64 { return m.rate }

// Buffered returns the ranges the host said it holds.
func (m *MediaElement) Buffered() []TimeRange { return append([]TimeRange(nil), m.buffered...) }

// VideoWidth returns the video's width in pixels, 0 until known: the size of
// the latest frame, else the size the metadata gave.
func (m *MediaElement) VideoWidth() int {
	if m.frame.w > 0 {
		return m.frame.w
	}
	return m.vw
}

// VideoHeight returns the video's height in pixels, 0 until known.
func (m *MediaElement) VideoHeight() int {
	if m.frame.w > 0 {
		return m.frame.h
	}
	return m.vh
}

// Fullscreen reports whether the host showed the element full screen.
func (m *MediaElement) Fullscreen() bool { return m.fullscreen }

// PictureInPicture reports whether the video is in its floating window.
func (m *MediaElement) PictureInPicture() bool { return m.pip }

// CanPlayType asks the host whether it can play a type; without a host the
// answer is CanPlayNo.
func (m *MediaElement) CanPlayType(mimeType string) CanPlay {
	if h := m.p.mediaOf().host; h != nil {
		return h.CanPlayType(mimeType)
	}
	return CanPlayNo
}

// Load runs the media element load algorithm again (HTML Standard section
// 4.8.11.5): it drops the resource, fires abort and emptied as the standard
// says, and chooses a resource anew.
func (m *MediaElement) Load() {
	if m.p.mediaOf().host == nil {
		return
	}
	m.load()
}

// load is the load algorithm.
func (m *MediaElement) load() {
	if m.opening {
		return
	}
	ms := m.p.mediaOf()
	m.loaded = true
	m.key = m.sourceKey()
	hadState := m.network != MediaNetworkEmpty
	if m.network == MediaNetworkLoading || m.network == MediaNetworkIdle {
		m.fire("abort")
	}
	m.drop()
	if hadState {
		wasPaused, t := m.paused, m.curTime
		m.reset()
		m.fire("emptied")
		if !wasPaused || t != 0 {
			m.fire("timeupdate")
		}
	} else {
		m.reset()
	}
	m.p.mediaDimsChanged(m)
	m.stateChanged()
	if ms.host == nil {
		return
	}
	m.selectResource()
}

// sourceKey is the attributes a load reads: a change reloads the element.
func (m *MediaElement) sourceKey() string {
	t := m.p.tree
	src, has := t.Attr(m.id, "src")
	k := ""
	if has {
		k = "s" + src
	}
	for c := t.nodes[m.id].first; c != NoNode; c = t.nodes[c].next {
		if t.nodes[c].tag == "source" && t.nodes[c].kind == NodeElement {
			s, _ := t.Attr(c, "src")
			ty, _ := t.Attr(c, "type")
			k += "\x00" + s + "\x01" + ty
		}
	}
	return k
}

// selectResource is the resource selection algorithm (HTML Standard section
// 4.8.11.5), run at once: a src attribute, else the first source child the
// host accepts.
func (m *MediaElement) selectResource() {
	p, t := m.p, m.p.tree
	if v, has := t.Attr(m.id, "src"); has {
		m.network = MediaNetworkLoading
		m.fire("loadstart")
		if trimSpace(v) == "" || !m.tryOpen(m.id, trimSpace(v), "") {
			m.failLoad()
			m.fire("error")
		}
		return
	}
	anySource := false
	for c := t.nodes[m.id].first; c != NoNode; c = t.nodes[c].next {
		if t.nodes[c].tag != "source" || t.nodes[c].kind != NodeElement {
			continue
		}
		src, ok := t.Attr(c, "src")
		if !ok {
			continue
		}
		if !anySource {
			anySource = true
			m.network = MediaNetworkLoading
			m.fire("loadstart")
		}
		ty, _ := t.Attr(c, "type")
		if ty != "" && p.mediaOf().host.CanPlayType(ty) == CanPlayNo {
			m.fireOn(c, "error")
			continue
		}
		if trimSpace(src) != "" && m.tryOpen(c, trimSpace(src), ty) {
			return
		}
		m.fireOn(c, "error")
	}
	if anySource {
		m.network = MediaNetworkNoSource
		m.stateChanged()
	}
}

// failLoad records that no resource could be loaded.
func (m *MediaElement) failLoad() {
	m.err = &MediaError{Code: MediaErrSrcNotSupported}
	m.network = MediaNetworkNoSource
	m.stateChanged()
}

// tryOpen asks the host to open a resource; it reports whether it did.
func (m *MediaElement) tryOpen(owner NodeID, src, typ string) bool {
	p := m.p
	url := p.resolveURL(src)
	m.gen++
	sink := &MediaSink{p: p, m: m, gen: m.gen}
	pre, _ := p.tree.Attr(m.id, "preload")
	switch asciiLower(pre) {
	case "none", "metadata", "auto":
		pre = asciiLower(pre)
	case "":
		pre = "metadata"
	default:
		pre = "metadata"
	}
	// currentSrc is set before the fetch, so it names the address of a resource
	// that then failed (HTML Standard section 4.8.11.5, resource selection).
	m.currentSrc = url
	m.opening = true
	pl, err := p.mediaOf().host.Open(MediaRequest{
		Element: m.id, URL: url, Type: typ, Audio: m.audio, Preload: pre,
		Volume: m.volume, Muted: m.muted, Rate: m.rate, Loop: m.Loop(), Autoplay: m.Autoplay(), Sink: sink,
	})
	m.opening = false
	if err != nil || pl == nil {
		return false
	}
	m.player = pl
	return true
}

// Play starts playback (HTML Standard section 4.8.11.8): it loads the
// element first when it has no resource yet, restarts a finished one, and
// fires play, then playing or waiting. It returns the element's error when
// its resource failed.
func (m *MediaElement) Play() error {
	if m.err != nil && m.player == nil {
		return m.err
	}
	if m.p.mediaOf().host != nil && !m.loaded {
		m.load()
	}
	if m.network == MediaNetworkEmpty && m.player == nil {
		return nil
	}
	if m.player == nil {
		if m.err != nil {
			return m.err
		}
		return nil
	}
	if m.Ended() {
		m.seek(0)
	}
	if m.paused {
		m.paused = false
		m.fire("play")
		if m.ready <= MediaHaveCurrentData {
			m.fire("waiting")
			m.buffering = m.ready >= MediaHaveMetadata || m.network == MediaNetworkLoading
		} else {
			m.fire("playing")
		}
		m.stateChanged()
	}
	m.player.Play()
	return nil
}

// Pause pauses playback (HTML Standard section 4.8.11.8): it fires timeupdate
// and pause when the element was playing.
func (m *MediaElement) Pause() {
	if m.player == nil && m.paused {
		return
	}
	if !m.paused {
		m.paused = true
		m.buffering = false
		if m.player != nil {
			m.player.Pause()
		}
		m.fire("timeupdate")
		m.fire("pause")
		m.stateChanged()
	}
}

// SetCurrentTime seeks (HTML Standard section 4.8.11.9). Before the metadata
// it is remembered and applied then. A time past the duration seeks to the
// end and a negative time to the start; NaN is an error ([ErrMediaRange]) and
// seeks nowhere.
func (m *MediaElement) SetCurrentTime(seconds float64) error {
	if math.IsNaN(seconds) {
		return ErrMediaRange
	}
	if seconds < 0 {
		seconds = 0
	}
	if m.ready == MediaHaveNothing || m.player == nil {
		m.pendingSeek = seconds
		m.curTime = seconds
		m.touchUI()
		return nil
	}
	m.seek(seconds)
	return nil
}

func (m *MediaElement) seek(t float64) {
	if m.player == nil {
		return
	}
	if !math.IsNaN(m.duration) && t > m.duration {
		t = m.duration
	}
	if t < 0 || math.IsNaN(t) {
		t = 0
	}
	if m.seeking {
		// A new seek takes over; no seeked for the old one.
		m.seeking = false
	}
	m.seeking = true
	m.playedOut = false
	m.stalled = false
	m.curTime = t
	m.fire("seeking")
	m.player.Seek(t)
	m.stateChanged()
}

// SetVolume sets the volume; a value outside 0 to 1 is an error
// (ErrMediaRange). volumechange fires when it differs.
func (m *MediaElement) SetVolume(v float64) error {
	if math.IsNaN(v) || v < 0 || v > 1 {
		return ErrMediaRange
	}
	m.ui.volSet = true
	if v == m.volume {
		return nil
	}
	m.volume = v
	if m.player != nil {
		m.player.SetVolume(v)
	}
	m.fire("volumechange")
	m.stateChanged()
	return nil
}

// SetMuted mutes or unmutes; volumechange fires when it differs.
func (m *MediaElement) SetMuted(v bool) {
	if v == m.muted {
		return
	}
	m.muted = v
	if m.player != nil {
		m.player.SetMuted(v)
	}
	m.fire("volumechange")
	m.stateChanged()
}

// SetPlaybackRate sets the speed. A rate that is not a finite positive number
// is an error (ErrMediaRange); ratechange fires when it differs.
func (m *MediaElement) SetPlaybackRate(r float64) error {
	if math.IsNaN(r) || math.IsInf(r, 0) || r <= 0 || r > 16 {
		return ErrMediaRange
	}
	m.defaultRate = r
	if r == m.rate {
		return nil
	}
	m.rate = r
	if m.player != nil {
		m.player.SetPlaybackRate(r)
	}
	m.fire("ratechange")
	m.touchUI()
	return nil
}

// RequestFullscreen asks the host to show the element full screen. The host
// answers through [MediaSink.FullscreenChanged]. It returns
// [ErrMediaNotSupported] when the host has no [MediaFullscreenHost].
func (m *MediaElement) RequestFullscreen() error { return m.setFullscreen(true) }

// ExitFullscreen asks the host to leave full screen. It returns
// [ErrMediaNotSupported] when the host has no [MediaFullscreenHost].
func (m *MediaElement) ExitFullscreen() error { return m.setFullscreen(false) }

func (m *MediaElement) setFullscreen(enter bool) error {
	h, ok := m.p.mediaOf().host.(MediaFullscreenHost)
	if !ok {
		return ErrMediaNotSupported
	}
	h.SetFullscreen(m.id, enter)
	return nil
}

// RequestPictureInPicture asks the host to move the video to its floating
// window. It returns [ErrMediaNotSupported] for audio or when the host has no
// [MediaPictureInPictureHost].
func (m *MediaElement) RequestPictureInPicture() error { return m.setPictureInPicture(true) }

// ExitPictureInPicture asks the host to bring the video back from its floating
// window, with the errors of [MediaElement.RequestPictureInPicture].
func (m *MediaElement) ExitPictureInPicture() error { return m.setPictureInPicture(false) }

func (m *MediaElement) setPictureInPicture(enter bool) error {
	if m.audio {
		return ErrMediaNotSupported
	}
	h, ok := m.p.mediaOf().host.(MediaPictureInPictureHost)
	if !ok {
		return ErrMediaNotSupported
	}
	h.SetPictureInPicture(m.id, enter)
	return nil
}

// features returns the overflow menu entries the host offers.
func (m *MediaElement) features() MediaMenuFeatures {
	h := m.p.mediaOf().host
	if h == nil {
		return 0
	}
	if f, ok := h.(MediaMenuHost); ok {
		fe := f.MediaMenuFeatures()
		if m.audio {
			fe &^= MediaMenuPictureInPicture
		}
		return fe
	}
	fe := MediaMenuPlaybackRate
	if _, ok := h.(MediaPictureInPictureHost); ok && !m.audio {
		fe |= MediaMenuPictureInPicture
	}
	return fe
}

// ---- reports from the host ----

func (m *MediaElement) gotMetadata(d float64, w, h int) {
	if d < 0 {
		d = math.NaN()
	}
	m.duration = d
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	if !m.audio && (w != m.vw || h != m.vh) {
		m.vw, m.vh = w, h
		m.p.mediaDimsChanged(m)
	}
	m.fire("durationchange")
	if m.ready < MediaHaveMetadata {
		m.ready = MediaHaveMetadata
	}
	m.fire("loadedmetadata")
	if m.pendingSeek >= 0 {
		t := m.pendingSeek
		m.pendingSeek = -1
		m.seek(t)
	}
	m.stateChanged()
}

func (m *MediaElement) setReady(n MediaReadyState) {
	if n > MediaHaveEnoughData {
		n = MediaHaveEnoughData
	}
	old := m.ready
	if n == old {
		return
	}
	m.ready = n
	if n < old {
		if old >= MediaHaveFutureData && n <= MediaHaveCurrentData && !m.paused && !m.Ended() {
			m.fire("timeupdate")
			m.fire("waiting")
			m.buffering = true
		}
		m.stateChanged()
		return
	}
	m.stalled = false
	if old <= MediaHaveMetadata && n >= MediaHaveCurrentData && !m.hadData {
		m.hadData = true
		m.fire("loadeddata")
	}
	if old <= MediaHaveCurrentData && n >= MediaHaveFutureData {
		m.fire("canplay")
		if !m.paused {
			m.buffering = false
			m.fire("playing")
		}
		if m.paused && m.Autoplay() && m.player != nil && !m.ui.autoplayed {
			m.ui.autoplayed = true
			m.paused = false
			m.fire("play")
			m.fire("playing")
			m.player.Play()
		}
	}
	if old <= MediaHaveFutureData && n == MediaHaveEnoughData {
		m.fire("canplaythrough")
		if m.network == MediaNetworkLoading {
			m.network = MediaNetworkIdle
		}
	}
	m.stateChanged()
}

// timeupdateEvery is the longest a playing element goes without timeupdate,
// in ms of page time (HTML Standard section 4.8.11.8: 15 to 250 ms).
const timeupdateEvery = 250

func (m *MediaElement) gotTime(t float64) {
	if math.IsNaN(t) || t < 0 {
		return
	}
	if t == m.curTime && !m.seeking {
		return
	}
	m.curTime = t
	m.stalled = false
	if m.seeking {
		m.touchUI()
		return
	}
	now := m.p.in().now
	if m.paused || m.lastTimeFired < 0 || now-m.lastTimeFired >= timeupdateEvery {
		m.lastTimeFired = now
		m.fire("timeupdate")
	}
	m.stateChanged()
}

func (m *MediaElement) gotSeeked() {
	if !m.seeking {
		return
	}
	m.seeking = false
	m.stalled = false
	m.fire("timeupdate")
	m.fire("seeked")
	m.stateChanged()
}

func (m *MediaElement) gotEnded() {
	if m.Loop() {
		m.seek(0)
		return
	}
	if !math.IsNaN(m.duration) {
		m.curTime = m.duration
	}
	m.playedOut = true
	m.fire("timeupdate")
	if !m.paused {
		m.paused = true
		m.buffering = false
		m.fire("pause")
	}
	m.fire("ended")
	m.stateChanged()
}

func (m *MediaElement) gotFailed(code MediaErrorCode, msg string) {
	m.err = &MediaError{Code: code, Message: msg}
	m.buffering = false
	if m.ready == MediaHaveNothing {
		m.network = MediaNetworkNoSource
	} else {
		m.network = MediaNetworkIdle
	}
	m.fire("error")
	m.stateChanged()
}

func (m *MediaElement) gotFrame(f MediaFrame) {
	w, h := f.Width, f.Height
	if f.Image != nil {
		b := f.Image.Bounds()
		w, h = b.Dx(), b.Dy()
	}
	if w <= 0 || h <= 0 || w > 1<<15 || h > 1<<15 {
		return
	}
	resized := w != m.frame.w || h != m.frame.h
	m.frame.img, m.frame.handle, m.frame.w, m.frame.h = f.Image, f.Handle, w, h
	m.frame.gen++
	ms := m.p.mediaOf()
	ms.frameGn++
	if resized {
		m.p.mediaDimsChanged(m)
	}
}

// ---- the page's side ----

// refreshMedia runs with the controls' refresh on every layout: it adds the
// elements the page does not know yet and lets go of the removed ones.
func (p *Page) refreshMedia() {
	ms := p.media
	if ms == nil {
		return
	}
	t := p.tree
	n := 0
	for _, m := range ms.list {
		nd := &t.nodes[m.id]
		if int(m.id) >= len(t.nodes) || nd.removed || nd.kind != NodeElement || (m.id != t.root && nd.parent == NoNode) || !p.attachedToRoot(m.id) {
			m.drop()
			delete(ms.byID, m.id)
			continue
		}
		ms.list[n] = m
		n++
	}
	for i := n; i < len(ms.list); i++ {
		ms.list[i] = nil
	}
	ms.list = ms.list[:n]
}

// mediaSee registers a video or audio node met while the page scans for
// controls, so its state is there to paint and to act on.
func (p *Page) mediaSee(id NodeID) { p.MediaElement(id) }

// attachedToRoot reports whether a node is below the tree's root.
func (p *Page) attachedToRoot(id NodeID) bool {
	t := p.tree
	for n, i := id, 0; n != NoNode && i < 1<<20; i++ {
		if n == t.root {
			return true
		}
		if !t.valid(n) {
			return false
		}
		n = t.nodes[n].parent
	}
	return false
}

// mediaPump starts the loads that layout found due: new elements and ones
// whose sources changed. It runs after a layout, so the events it fires see a
// settled page.
func (p *Page) mediaPump() {
	ms := p.media
	if ms == nil || ms.host == nil || p.inLayout {
		return
	}
	for i := 0; i < len(ms.list); i++ {
		m := ms.list[i]
		if !m.loaded {
			m.load()
		} else if k := m.sourceKey(); k != m.key {
			m.load()
		}
	}
}

// mediaDimsChanged lays an element out again: the size it takes from its
// frame or its poster changed.
func (p *Page) mediaDimsChanged(m *MediaElement) {
	if m.audio {
		return
	}
	t := p.tree
	if !t.valid(m.id) {
		return
	}
	t.markDirty(m.id)
	if int(m.id) < len(p.boxOf) {
		if b := p.boxOf[m.id]; b != nil {
			b.replaced = nil
			b.markDirty()
		}
	}
}

// PatchMedia brings a display list the last paint made up to date with the
// video frames and control state that changed since: a new frame of the same
// size only damages the video's image item, and d gets its bounds. It returns
// true when the list needs a paint after all: the controls changed, or a
// frame has no item in the list yet. Call it after the host's sink reports.
func (p *Page) PatchMedia(l *DisplayList, d *DamageRegion) (needPaint bool) {
	ms := p.media
	if ms == nil {
		return false
	}
	if ms.uiGen != ms.paintedUI {
		return true
	}
	if ms.frameGn == ms.paintedFrame {
		return false
	}
	for _, m := range ms.list {
		if m.frame.page == 0 || m.frame.img == nil && m.frame.handle == 0 {
			continue
		}
		if m.frame.painted == m.frame.gen {
			continue
		}
		p.mediaFrameImage(m)
		if l.InvalidateImage(m.frame.page, d) == 0 {
			return true
		}
		m.frame.painted = m.frame.gen
	}
	ms.paintedFrame = ms.frameGn
	return false
}

// mediaPainted records that a paint saw every frame and control state.
func (p *Page) mediaPainted() {
	if ms := p.media; ms != nil {
		ms.paintedUI, ms.paintedFrame = ms.uiGen, ms.frameGn
		for _, m := range ms.list {
			m.frame.painted = m.frame.gen
		}
	}
}

// String describes the element for diagnostics.
func (m *MediaElement) String() string {
	return fmt.Sprintf("media(node %d, ready %d, t=%.2f)", m.id, m.ready, m.curTime)
}

// toggleFullscreen is the full screen button: it asks for the other state, and
// a host without full screen support leaves the element as it is.
func (m *MediaElement) toggleFullscreen() {
	if m.fullscreen {
		_ = m.ExitFullscreen()
	} else {
		_ = m.RequestFullscreen()
	}
}

// togglePictureInPicture is the picture in picture menu entry.
func (m *MediaElement) togglePictureInPicture() {
	if m.pip {
		_ = m.ExitPictureInPicture()
	} else {
		_ = m.RequestPictureInPicture()
	}
}
