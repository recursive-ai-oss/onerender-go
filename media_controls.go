package onerender

import (
	"math"

	"recursiveai.org/go/onehtml"
)

// The built-in controls of video and audio elements (HTML Standard section
// 15.5.4, the media element's user interface). They are painted from the
// element's state, not made of DOM, so author rules cannot reach them; the
// sizes and colours are those observed in browsers.

const (
	partMedia     = 370 // + index: the shapes of the controls
	partMediaMenu = 372 // + index: the overflow menu
)

// mediaPartKind names a control of the bar.
type mediaPartKind uint8

const (
	mpNone mediaPartKind = iota
	mpPlay
	mpVolume
	mpMute
	mpFullscreen
	mpOverflow
	mpTimeline
	mpTime
	mpCount
)

// mediaTabOrder is the order sequential navigation visits the parts in.
// A video's timeline comes last; an audio element's comes right after the
// play button (observed in Chrome).
var mediaTabOrder = [...]mediaPartKind{mpPlay, mpVolume, mpMute, mpFullscreen, mpOverflow, mpTimeline}
var audioTabOrder = [...]mediaPartKind{mpPlay, mpTimeline, mpVolume, mpMute, mpFullscreen, mpOverflow}

func tabOrderOf(audio bool) []mediaPartKind {
	if audio {
		return audioTabOrder[:]
	}
	return mediaTabOrder[:]
}

// Sizes of the controls in CSS px.
const (
	mediaBarH      = 48  // video: height of the bar of buttons
	mediaTimelineH = 24  // video: height of the timeline row under it
	mediaBtnV      = 48  // video: a button's box
	mediaBtnA      = 32  // audio: a button's box
	mediaScrim     = 106 // video: height of the shade under the bar
	mediaAudioH    = 54  // audio: height of the pill
	mediaMenuW     = 200
	mediaMenuRowH  = 46
	// An audio element's menu, observed in Chrome: the speed list's rows are
	// a little taller, the panel ends 15 px above the bottom of the pill and
	// is no taller than 250 px, scrolling past that.
	mediaMenuListRowH = 48
	mediaMenuMaxH     = 250
	mediaMenuPillGap  = 15
	mediaHideAfterMs  = 3000
)

// mediaUI is the state of the controls: what the pointer and the keyboard
// are on, and the overflow menu.
type mediaUI struct {
	styled     uint8
	volSet     bool // the volume was set, by the page's user or the host
	autoplayed bool
	over       bool          // the pointer is over the element
	hover      mediaPartKind // the part under the pointer
	focus      mediaPartKind // the part with the keyboard focus, mpNone for the element
	down       mediaPartKind // the part being dragged or pressed
	surface    bool          // a press began on the picture
	swallow    bool          // the press closed the menu and does nothing else
	lastMove   float64       // page time of the last pointer move over the element
	shown      bool          // whether the bar was shown at the last advance
	menu       uint8         // 0 closed, 1 the entries, 2 the speed list
	row        int           // the highlighted row of the menu, -1 for none
	scroll     int           // rows a video's menu is scrolled by
	scrollY    float64       // pixels an audio's menu is scrolled by
}

// mediaGeo is where the parts of the controls lie, in the coordinates of the
// area they were laid out in.
type mediaGeo struct {
	area   Rect // the element's padding box
	bar    Rect // the bar: the buttons, and under them the timeline of a video
	row    Rect // the row of buttons
	rect   [mpCount]Rect
	has    [mpCount]bool
	track  Rect // the timeline's track
	text   string
	textX  float64
	pill   Rect // the volume slider's pill, when open
	vol    Rect // its track
	hasP   bool
	audio  bool
	hasVol bool // there is a volume slider, shown or not
}

// mediaTimeText formats a time as the controls show it: m:ss, or h:mm:ss.
func mediaTimeText(sec float64) string {
	if math.IsNaN(sec) || math.IsInf(sec, 0) || sec < 0 {
		sec = 0
	}
	n := int(math.Floor(sec))
	h, m, s := n/3600, n/60%60, n%60
	b := make([]byte, 0, 8)
	if h > 0 {
		b = appendInt(b, h)
		b = append(b, ':', byte('0'+m/10), byte('0'+m%10))
	} else {
		b = appendInt(b, m)
	}
	b = append(b, ':', byte('0'+s/10), byte('0'+s%10))
	return string(b)
}

func appendInt(b []byte, n int) []byte {
	if n >= 10 {
		b = appendInt(b, n/10)
	}
	return append(b, byte('0'+n%10))
}

// timeLabel is the text of the time display for a width: the position and
// the duration when there is room and the duration is known.
func (m *MediaElement) timeLabel(withDuration bool) string {
	s := mediaTimeText(m.curTime)
	if withDuration && !math.IsInf(m.duration, 0) {
		// An unknown length reads as zero, as in browsers.
		d := m.duration
		if math.IsNaN(d) {
			d = 0
		}
		s += " / " + mediaTimeText(d)
	}
	return s
}

// mediaTextWidth estimates the width of a time label at 14px in the default
// sans face: layout and hit testing must not depend on shaping, and the
// label's glyphs are digits, colons, spaces and a slash.
func mediaTextWidth(s string, size float64) float64 {
	w := 0.0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			w += 0.556 * size
		default:
			w += 0.278 * size
		}
	}
	return w
}

// geo lays the controls out in an area.
func (m *MediaElement) geo(area Rect, volOpen bool) mediaGeo {
	g := mediaGeo{area: area, audio: m.audio}
	w := area.W
	if m.audio {
		m.geoAudio(&g, volOpen)
		return g
	}
	// Two rows: the buttons over the timeline, which spans the width less a
	// 16 px inset on each side and sits 24 px above the bottom edge.
	h := math.Min(area.H, mediaBarH)
	full := math.Min(area.H, mediaBarH+mediaTimelineH)
	g.bar = Rect{area.X, area.Y + area.H - full, area.W, full}
	g.row = Rect{area.X, g.bar.Y, area.W, h}
	box := float64(mediaBtnV)
	y := g.row.Y
	x, right := area.X, area.X+w
	if w >= 48 {
		g.set(mpOverflow, Rect{right - box, y, box, h})
		right -= box
	}
	if w >= 200 {
		g.set(mpFullscreen, Rect{right - box, y, box, h})
		right -= box
	}
	if w >= 170 {
		g.set(mpMute, Rect{right - box, y, box, h})
		right -= box
		g.hasVol = true
		if volOpen {
			// The slider floats over the end of the timeline.
			pw := 111.0
			g.pill = Rect{right - pw, y + (h-36)/2, pw, 36}
			g.vol = Rect{g.pill.X + 29, g.pill.Y + 16, 52, 4}
			g.hasP = true
			g.set(mpVolume, g.pill)
		}
	}
	if w >= 130 {
		g.set(mpPlay, Rect{x, y, box, h})
		x += box
	}
	if w >= 240 {
		g.text = m.timeLabel(w >= 290)
		g.textX = x
		x += mediaTextWidth(g.text, 14) + 8
	}
	if w >= 48 {
		bot := area.Y + area.H
		g.set(mpTimeline, intersectRect(Rect{area.X, bot - 34, w, 24}, area))
		g.track = Rect{area.X + 16, bot - 24, w - 32, 4}
	}
	return g
}

// geoAudio lays out an audio element's pill: the play button, the time, the
// timeline, the mute button and the overflow button in a row. Which parts show
// depends on the width and on whether the duration is known; the ones shown
// keep a least size, so in a narrow pill the last of them run past its end,
// where they are cut off (all observed in browsers, every 2 px of width).
func (m *MediaElement) geoAudio(g *mediaGeo, volOpen bool) {
	area, w := g.area, g.area.W
	h := math.Min(area.H, mediaAudioH)
	g.bar = Rect{area.X, area.Y, w, h}
	g.row = g.bar
	const box = float64(mediaBtnA)
	pad := math.Floor((h - box) / 2)
	y := area.Y + (h-box)/2
	// The least widths that show the duration, the time and the volume, and
	// the least length of the timeline's track.
	long, short, vol, minTrack := 180.0, 144.0, 128.0, 12.0
	if math.IsNaN(m.duration) {
		long, short, vol, minTrack = 212, 176, 144, 0
	}
	// Under 68 px the whole row moves off the start of the pill.
	x := area.X + pad - math.Max(0, 68-w)
	shift := x - area.X - pad
	if w >= 100 {
		g.set(mpPlay, Rect{x, y, box, box})
		x += box
	}
	if w >= short {
		g.text = m.timeLabel(w >= long)
		g.textX = x + 4
		x += 4 + mediaTextWidth(g.text, 14) + 8
	} else {
		x += 7
	}
	// x is where the timeline's box starts; it is never less than 24 px.
	buttons := box
	if w >= vol {
		buttons += box
	}
	right := math.Max(area.X+w-pad-buttons+shift, x+24)
	set := func(k mediaPartKind, r Rect) {
		if r.X < area.X+w {
			g.set(k, r)
		}
	}
	set(mpOverflow, Rect{right + buttons - box, y, box, box})
	if w >= vol {
		set(mpMute, Rect{right, y, box, box})
		g.hasVol = true
		if volOpen {
			// The slider's pill holds the slider and, at its end, the mute
			// button (observed in browsers); the timeline ends where it starts.
			g.pill = Rect{right - 67, area.Y + (h-32)/2, 100, 32}
			g.vol = Rect{g.pill.X + 17, g.pill.Y + 14, 51, 4}
			g.hasP = true
			g.set(mpVolume, g.pill)
			right, minTrack = g.pill.X, 0
		}
	}
	if track := math.Max(right-x-24, minTrack); track > 0 {
		set(mpTimeline, Rect{x, y, math.Max(right-x, track+12), box})
		g.track = Rect{x + 8, area.Y + h/2 - 2, track, 4}
	}
}

func (g *mediaGeo) set(k mediaPartKind, r Rect) {
	g.rect[k], g.has[k] = r, r.W > 0 && r.H > 0
}

// at returns the part a point is on.
func (g *mediaGeo) at(x, y float64) mediaPartKind {
	if g.hasP && !g.audio && g.pill.contains(x, y) {
		return mpVolume
	}
	for k := mpPlay; k < mpTime; k++ {
		if k != mpVolume && g.has[k] && g.rect[k].contains(x, y) {
			return k
		}
	}
	if g.hasP && g.pill.contains(x, y) {
		return mpVolume
	}
	return mpNone
}

func (r Rect) contains(x, y float64) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}

// volOpen reports whether the volume slider shows: the pointer or the
// keyboard is on the mute button or the slider.
func (m *MediaElement) volOpen() bool {
	u := &m.ui
	return (u.over && (u.hover == mpMute || u.hover == mpVolume)) ||
		u.focus == mpMute || u.focus == mpVolume || u.down == mpVolume
}

// barShown reports whether a video's bar is visible: while paused, over the
// element, with keyboard focus, or until three seconds after the pointer
// last moved while playing.
func (p *Page) mediaBarShown(m *MediaElement) bool {
	if m.audio {
		return true
	}
	u := &m.ui
	in := p.in()
	switch {
	case m.paused || m.Ended() || m.player == nil:
		return true
	case u.menu != 0 || u.down != mpNone:
		return true
	case in.focus == m.id && in.focusKeyboard:
		return true
	case u.over && in.now-u.lastMove < mediaHideAfterMs:
		return true
	}
	return false
}

// mediaArea is where the controls lie: the element's box inside its border,
// in client coordinates.
func (p *Page) mediaArea(id NodeID) (Rect, bool) {
	r, ok := p.BoundingClientRect(id)
	if !ok {
		return Rect{}, false
	}
	if st := p.tree.nodes[id].style; st != nil {
		l, t := borderUsed(st, EdgeLeft), borderUsed(st, EdgeTop)
		rr, b := borderUsed(st, EdgeRight), borderUsed(st, EdgeBottom)
		r = Rect{r.X + l, r.Y + t, math.Max(0, r.W-l-rr), math.Max(0, r.H-t-b)}
	}
	return r, true
}

// mediaWithControls returns the element at a node when it has controls the
// user can reach.
func (p *Page) mediaWithControls(id NodeID) *MediaElement {
	if p.media == nil {
		return nil
	}
	m := p.media.byID[id]
	if m == nil || !m.Controls() {
		return nil
	}
	return m
}

// ---- state for style rules ----

// mediaStyleBits is what style rules can match on: :playing, :paused,
// :seeking, :buffering, :stalled, :muted and :volume-locked.
func (m *MediaElement) styleBits() uint8 {
	var b uint8
	if m.IsPlaying() {
		b |= 1
	}
	if m.paused {
		b |= 2
	}
	if m.seeking {
		b |= 4
	}
	if m.buffering {
		b |= 8
	}
	if m.stalled {
		b |= 16
	}
	if m.muted {
		b |= 32
	}
	if m.volumeLocked {
		b |= 64
	}
	return b
}

// noteMediaState bumps the counter style reads when the element's state
// differs from the one the cascade last saw.
func (p *Page) noteMediaState(m *MediaElement) {
	if b := m.styleBits(); b != m.ui.styled {
		m.ui.styled = b
		ms := p.mediaOf()
		ms.styleGen++
		ms.styleStale = true
	}
}

// ---- pointer ----

// mediaPointer tracks the pointer over media elements: which part it is on,
// the drag of the timeline and the volume slider. t is the element under the
// pointer.
func (p *Page) mediaPointerMove(t NodeID, in PointerInput) {
	ms := p.media
	if ms == nil || len(ms.list) == 0 {
		return
	}
	now := p.in().now
	for _, m := range ms.list {
		if m.ui.menu != 0 {
			p.mediaMenuHover(m, in.X, in.Y)
		}
		if m.ui.down == mpTimeline || m.ui.down == mpVolume {
			p.mediaDrag(m, in.X)
			continue
		}
		over := m.id == t && m.Controls()
		part := mpNone
		if over {
			if area, ok := p.mediaArea(m.id); ok && p.mediaBarShown(m) {
				g := m.geo(area, m.volOpen())
				part = g.at(in.X, in.Y)
				if part == mpNone && g.hasP {
					part = mpVolume
				}
			}
		}
		if over != m.ui.over || part != m.ui.hover {
			m.ui.over, m.ui.hover = over, part
			m.touchUI()
		}
		if over {
			if m.ui.lastMove != now {
				m.ui.lastMove = now
				m.touchUI()
			}
		}
	}
}

// mediaPointerLeave clears the hover of every element: the pointer left the
// page.
func (p *Page) mediaPointerLeave() {
	if p.media == nil {
		return
	}
	for _, m := range p.media.list {
		if m.ui.over || m.ui.hover != mpNone {
			m.ui.over, m.ui.hover = false, mpNone
			m.touchUI()
		}
	}
}

// mediaMenuPress handles a press while a menu is open: a row picks, anywhere
// else closes the menu and the press does nothing more. It reports whether
// the press is used up.
func (p *Page) mediaMenuPress(in PointerInput) bool {
	if p.media == nil {
		return false
	}
	for _, m := range p.media.list {
		if m.ui.menu == 0 {
			continue
		}
		if row, ok := p.mediaMenuRowAt(m, in.X, in.Y); ok {
			p.mediaMenuPick(m, row)
			return true
		}
		m.ui.menu = 0
		m.ui.swallow = true
		m.touchUI()
		return false
	}
	return false
}

// mediaPress runs the default action of a primary press on an element.
func (p *Page) mediaPress(m *MediaElement, in PointerInput) {
	if m.ui.swallow {
		m.ui.swallow = false
		return
	}
	area, ok := p.mediaArea(m.id)
	if !ok || !m.Controls() {
		return
	}
	m.ui.focus = mpNone
	shown := p.mediaBarShown(m)
	g := m.geo(area, m.volOpen())
	part := mpNone
	if shown {
		part = g.at(in.X, in.Y)
	}
	m.ui.down = mpNone
	switch part {
	case mpNone:
		m.ui.surface = !m.audio && (!shown || !g.bar.contains(in.X, in.Y))
		return
	case mpPlay:
		m.togglePlay()
	case mpMute:
		m.SetMuted(!m.muted)
	case mpFullscreen:
		m.toggleFullscreen()
	case mpOverflow:
		p.mediaToggleMenu(m)
	case mpVolume:
		m.ui.down = mpVolume
		p.mediaDrag(m, in.X)
	case mpTimeline:
		m.ui.down = mpTimeline
		p.mediaDrag(m, in.X)
	}
	m.touchUI()
}

// mediaRelease ends a drag and completes a click on the picture.
func (p *Page) mediaRelease(in PointerInput) {
	if p.media == nil {
		return
	}
	for _, m := range p.media.list {
		if m.ui.down != mpNone {
			m.ui.down = mpNone
			m.touchUI()
		}
		if m.ui.surface {
			m.ui.surface = false
			if t := p.ElementFromPoint(in.X, in.Y); t == m.id && !m.audio {
				m.togglePlay()
			}
		}
		m.ui.swallow = false
	}
}

func (m *MediaElement) togglePlay() {
	if m.paused || m.Ended() {
		_ = m.Play()
	} else {
		m.Pause()
	}
}

// mediaDrag moves the timeline or the volume under a pointer at x.
func (p *Page) mediaDrag(m *MediaElement, x float64) {
	area, ok := p.mediaArea(m.id)
	if !ok {
		return
	}
	g := m.geo(area, m.volOpen())
	switch m.ui.down {
	case mpTimeline:
		if g.track.W <= 0 || math.IsNaN(m.duration) || math.IsInf(m.duration, 0) {
			return
		}
		f := math.Min(1, math.Max(0, (x-g.track.X)/g.track.W))
		if t := f * m.duration; t != m.curTime {
			m.SetCurrentTime(t)
		}
	case mpVolume:
		if !g.hasP || m.volumeLocked {
			return
		}
		f := math.Min(1, math.Max(0, (x-g.vol.X)/g.vol.W))
		if m.muted && f > 0 {
			m.SetMuted(false)
		}
		_ = m.SetVolume(f)
	}
}

// ---- keyboard ----

// mediaParts lists the parts the keyboard can visit, in order.
func (p *Page) mediaParts(m *MediaElement) []mediaPartKind {
	area, ok := p.mediaArea(m.id)
	if !ok {
		return nil
	}
	g := m.geo(area, false)
	var out []mediaPartKind
	for _, k := range tabOrderOf(m.audio) {
		if g.has[k] || k == mpVolume && g.hasVol {
			out = append(out, k)
		}
	}
	return out
}

// mediaTab moves the keyboard focus between the parts of the focused
// element's controls; it reports whether the key stayed inside the element.
func (p *Page) mediaTab(shift bool) bool {
	f := p.in().focus
	m := p.mediaWithControls(f)
	if m == nil {
		return false
	}
	parts := p.mediaParts(m)
	cur := -1
	for i, k := range parts {
		if k == m.ui.focus {
			cur = i
		}
	}
	next := cur + 1
	if shift {
		next = cur - 1
		if cur < 0 {
			return false
		}
	}
	if next >= len(parts) {
		return false
	}
	if next < 0 {
		m.ui.focus = mpNone
	} else {
		m.ui.focus = parts[next]
	}
	m.ui.menu = 0
	m.touchUI()
	return true
}

// mediaFocusChanged forgets the part focus of an element that lost the focus.
func (p *Page) mediaFocusChanged(old, now NodeID) {
	if p.media == nil {
		return
	}
	if m := p.media.byID[old]; m != nil && (m.ui.focus != mpNone || m.ui.menu != 0) {
		m.ui.focus, m.ui.menu = mpNone, 0
		m.touchUI()
	}
	if m := p.media.byID[now]; m != nil {
		m.touchUI()
	}
}

// mediaKey gives a key to the focused media element and reports whether it
// was used (HTML Standard section 15.5.4 leaves the keys to the browser:
// these are the ones its players share).
func (p *Page) mediaKey(k KeyInput) bool {
	m := p.mediaWithControls(p.in().focus)
	if m == nil {
		return false
	}
	if k.Modifiers&(ModControl|ModAlt|ModMeta) != 0 {
		return false
	}
	u := &m.ui
	if u.menu != 0 {
		return p.mediaMenuKey(m, k)
	}
	activate := k.Key == "Enter" || k.Key == " "
	switch u.focus {
	case mpPlay:
		if activate {
			m.togglePlay()
			return true
		}
	case mpMute:
		if activate {
			m.SetMuted(!m.muted)
			return true
		}
	case mpFullscreen:
		if activate {
			m.toggleFullscreen()
			return true
		}
	case mpOverflow:
		if activate || k.Key == "ArrowUp" {
			p.mediaToggleMenu(m)
			u.row = 0
			return true
		}
	case mpVolume:
		step := 0.0
		switch k.Key {
		case "ArrowRight", "ArrowUp":
			step = 0.1
		case "ArrowLeft", "ArrowDown":
			step = -0.1
		case "Home":
			step = -1
		case "End":
			step = 1
		}
		if step != 0 {
			if !m.volumeLocked {
				v := math.Min(1, math.Max(0, math.Round((m.volume+step)*100)/100))
				if m.muted && v > 0 {
					m.SetMuted(false)
				}
				_ = m.SetVolume(v)
			}
			return true
		}
	case mpTimeline:
		if p.mediaSeekKey(m, k, 5, true) {
			return true
		}
	}
	if u.focus != mpNone && u.focus != mpTimeline && u.focus != mpVolume && (activate) {
		return true
	}
	// The shortcuts of the element itself.
	switch k.Key {
	case " ", "Enter":
		if u.focus == mpNone {
			m.togglePlay()
			return true
		}
	case "k", "K":
		m.togglePlay()
		return true
	case "m", "M":
		m.SetMuted(!m.muted)
		return true
	case "f", "F":
		if !m.audio {
			m.toggleFullscreen()
			return true
		}
	case "j", "J":
		m.SetCurrentTime(m.curTime - 10)
		return true
	case "l", "L":
		m.SetCurrentTime(m.curTime + 10)
		return true
	case "ArrowLeft", "ArrowRight", "Home", "End", "PageUp", "PageDown":
		if u.focus == mpNone {
			return p.mediaSeekKey(m, k, 5, true)
		}
	case "ArrowUp", "ArrowDown":
		if u.focus == mpNone {
			v := m.volume + 0.1
			if k.Key == "ArrowDown" {
				v = m.volume - 0.1
			}
			v = math.Min(1, math.Max(0, math.Round(v*100)/100))
			_ = m.SetVolume(v)
			return true
		}
	}
	return false
}

// mediaSeekKey seeks by a key: arrows by step seconds, PageUp and PageDown
// by a tenth of the duration, Home and End to the ends.
func (p *Page) mediaSeekKey(m *MediaElement, k KeyInput, step float64, arrows bool) bool {
	d := m.duration
	if math.IsNaN(d) || math.IsInf(d, 0) {
		d = 0
	}
	switch k.Key {
	case "ArrowRight", "ArrowUp":
		m.SetCurrentTime(m.curTime + step)
	case "ArrowLeft", "ArrowDown":
		m.SetCurrentTime(m.curTime - step)
	case "PageUp":
		m.SetCurrentTime(m.curTime + d/10)
	case "PageDown":
		m.SetCurrentTime(m.curTime - d/10)
	case "Home":
		m.SetCurrentTime(0)
	case "End":
		m.SetCurrentTime(d)
	default:
		return false
	}
	return true
}

// ---- time ----

// mediaAdvance runs when page time moves: a bar that hides after the pointer
// rested is painted again.
func (p *Page) mediaAdvance() {
	ms := p.media
	if ms == nil {
		return
	}
	for _, m := range ms.list {
		if m.audio || !m.Controls() {
			continue
		}
		if s := p.mediaBarShown(m); s != m.ui.shown {
			m.ui.shown = s
			m.touchUI()
		}
	}
}

// ---- overflow menu ----

var mediaRates = [...]float64{0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2}

type mediaMenuRow struct {
	label   string
	checked bool
	header  bool
	rate    float64
	action  uint8 // 1 speed list, 2 picture in picture, 3 a rate, 4 back
}

// menuRows lists the rows of the open menu.
func (m *MediaElement) menuRows() []mediaMenuRow {
	var rows []mediaMenuRow
	f := m.features()
	switch m.ui.menu {
	case 1:
		if f&MediaMenuPlaybackRate != 0 {
			rows = append(rows, mediaMenuRow{label: "Playback speed", action: 1})
		}
		if f&MediaMenuPictureInPicture != 0 {
			rows = append(rows, mediaMenuRow{label: "Picture in picture", action: 2, checked: m.pip})
		}
	case 2:
		rows = append(rows, mediaMenuRow{label: "Playback speed", header: true, action: 4})
		for _, r := range mediaRates {
			lab := formatRate(r)
			if r == 1 {
				lab = "Normal"
			}
			rows = append(rows, mediaMenuRow{label: lab, checked: m.rate == r, rate: r, action: 3})
		}
	}
	return rows
}

// formatRate writes a playback rate as the menu shows it: 0.25, 1.5, 2.
func formatRate(r float64) string {
	switch r {
	case 0.25:
		return "0.25"
	case 0.5:
		return "0.5"
	case 0.75:
		return "0.75"
	case 1.25:
		return "1.25"
	case 1.5:
		return "1.5"
	case 1.75:
		return "1.75"
	case 2:
		return "2"
	}
	return "1"
}

// mediaToggleMenu opens the overflow menu, or closes it. With no entry to
// offer the button does nothing.
func (p *Page) mediaToggleMenu(m *MediaElement) {
	if m.ui.menu != 0 {
		m.ui.menu = 0
		m.touchUI()
		return
	}
	m.ui.menu = 1
	if len(m.menuRows()) == 0 {
		m.ui.menu = 0
		return
	}
	m.ui.row, m.ui.scroll, m.ui.scrollY = -1, 0, 0
	if m.audio {
		// Chrome's audio menu opens with its first entry highlighted.
		m.ui.row = 0
	}
	m.touchUI()
}

// menuGeo returns the panel of the open menu and how many rows show.
func (p *Page) menuGeo(m *MediaElement) (panel Rect, rows, first int, ok bool) {
	area, found := p.mediaArea(m.id)
	if !found || m.ui.menu == 0 {
		return Rect{}, 0, 0, false
	}
	// The panel sits above the button bar: for a video 48 px up from the
	// bottom edge, whatever the timeline row below it.
	anchor := m.geo(area, false).bar.Y
	if !m.audio {
		anchor = area.Y + area.H - mediaBarH
	}
	all := len(m.menuRows())
	if all == 0 {
		return Rect{}, 0, 0, false
	}
	inset := 4.0
	if m.audio {
		inset = 14
	}
	rows = all
	if !m.audio {
		// The entries panel stays inside the element and scrolls there. The
		// speed list rises above the element as far as the top of the page,
		// as Chrome's does, and takes the pointer wherever it is drawn.
		top := area.Y
		if m.ui.menu == 2 {
			top = math.Min(top, p.scrollY)
		}
		room := int(math.Floor((area.Y + area.H - mediaBarH - 4 - top) / mediaMenuRowH))
		if room < 1 {
			room = 1
		}
		if rows > room {
			rows = room
		}
	}
	first = m.ui.scroll
	if first > all-rows {
		first = all - rows
	}
	if first < 0 {
		first = 0
	}
	h := float64(rows) * mediaMenuRowH
	panel = Rect{area.X + area.W - inset - mediaMenuW, anchor - 4 - h, mediaMenuW, h}
	return panel, rows, first, true
}

// mediaMenuView is the open menu laid out in pixels: its panel, the height of
// a row, how far the rows are scrolled and their total height.
type mediaMenuView struct {
	panel            Rect
	rowH, off, total float64
}

// menuView lays out the open menu of a media element. A video's menu keeps
// whole rows (see menuGeo); an audio's panel ends above the pill's bottom, is
// as tall as its rows up to a cap and scrolls by pixels.
func (p *Page) menuView(m *MediaElement) (v mediaMenuView, ok bool) {
	if !m.audio {
		panel, _, first, ok := p.menuGeo(m)
		if !ok {
			return v, false
		}
		n := float64(len(m.menuRows()))
		return mediaMenuView{panel, mediaMenuRowH, float64(first) * mediaMenuRowH, n * mediaMenuRowH}, true
	}
	area, found := p.mediaArea(m.id)
	n := len(m.menuRows())
	if !found || m.ui.menu == 0 || n == 0 {
		return v, false
	}
	rowH := float64(mediaMenuRowH)
	if m.ui.menu == 2 {
		rowH = mediaMenuListRowH
	}
	total := float64(n) * rowH
	h := math.Min(total, mediaMenuMaxH)
	bottom := area.Y + math.Min(area.H, mediaAudioH) - mediaMenuPillGap
	v.panel = Rect{area.X + area.W - 14 - mediaMenuW, bottom - h, mediaMenuW, h}
	v.rowH, v.total = rowH, total
	v.off = math.Max(0, math.Min(m.ui.scrollY, total-h))
	return v, true
}

// mediaMenuScrollTo keeps the pixel range [top, bottom) of an audio menu's
// rows on show, moving as little as it takes.
func (p *Page) mediaMenuReveal(m *MediaElement, top, bottom float64) {
	v, ok := p.menuView(m)
	if !ok || !m.audio {
		return
	}
	off := v.off
	if top < off {
		off = top
	} else if bottom > off+v.panel.H {
		off = bottom - v.panel.H
	}
	m.ui.scrollY = math.Max(0, math.Min(off, v.total-v.panel.H))
}

// mediaMenuWheel scrolls an open menu a wheel turn over its panel by delta
// pixels, and reports whether the turn was over a menu.
func (p *Page) mediaMenuWheel(x, y, dy float64, mode WheelMode) bool {
	if p.media == nil || math.IsNaN(x) || math.IsNaN(y) {
		return false
	}
	for _, m := range p.media.list {
		if m.ui.menu == 0 {
			continue
		}
		v, ok := p.menuView(m)
		if !ok || !v.panel.contains(x, y) {
			continue
		}
		opt := p.in().opts
		switch mode {
		case WheelLine:
			dy *= opt.LineScrollPixels
		case WheelPage:
			dy *= opt.PageScrollFraction * v.panel.H
		}
		if m.audio {
			m.ui.scrollY = math.Max(0, math.Min(v.off+dy, v.total-v.panel.H))
		} else if len(m.menuRows()) > 0 {
			// Whole rows for a video: at least one per turn, in its direction.
			steps := int(math.Round(math.Abs(dy) / mediaMenuRowH))
			if steps == 0 && dy != 0 {
				steps = 1
			}
			if dy < 0 {
				steps = -steps
			}
			all := len(m.menuRows())
			shown := int(math.Round(v.panel.H / mediaMenuRowH))
			m.ui.scroll = max(0, min(m.ui.scroll+steps, all-shown))
		}
		m.touchUI()
		return true
	}
	return false
}

func (p *Page) mediaMenuRowAt(m *MediaElement, x, y float64) (int, bool) {
	v, ok := p.menuView(m)
	if !ok || !v.panel.contains(x, y) {
		return 0, false
	}
	i := int(math.Floor((y - v.panel.Y + v.off) / v.rowH))
	if i < 0 || i >= len(m.menuRows()) {
		return 0, false
	}
	return i, true
}

func (p *Page) mediaMenuHover(m *MediaElement, x, y float64) {
	row, ok := p.mediaMenuRowAt(m, x, y)
	if !ok {
		row = -1
	}
	if row != m.ui.row {
		m.ui.row = row
		m.touchUI()
	}
}

// mediaMenuPick runs a row of the menu.
func (p *Page) mediaMenuPick(m *MediaElement, row int) {
	rows := m.menuRows()
	if row < 0 || row >= len(rows) {
		return
	}
	r := rows[row]
	switch r.action {
	case 1:
		m.ui.menu, m.ui.row, m.ui.scroll = 2, 4, 0
		m.ui.scrollY = 0
		if m.audio {
			// The list opens with the current rate in the middle of the panel.
			if v, ok := p.menuView(m); ok {
				for i, r := range m.menuRows() {
					if r.action == 3 && r.rate == m.rate {
						m.ui.scrollY = (float64(i)+0.5)*v.rowH - v.panel.H/2
					}
				}
			}
		}
	case 2:
		m.ui.menu = 0
		m.togglePictureInPicture()
	case 3:
		_ = m.SetPlaybackRate(r.rate)
		m.ui.menu = 0
	case 4:
		m.ui.menu, m.ui.row = 1, 0
	}
	m.touchUI()
}

// mediaMenuKey handles keys while the menu is open.
func (p *Page) mediaMenuKey(m *MediaElement, k KeyInput) bool {
	u := &m.ui
	rows := m.menuRows()
	switch k.Key {
	case "Escape":
		u.menu = 0
	case "ArrowDown":
		if len(rows) > 0 {
			u.row = (u.row + 1 + len(rows)) % len(rows)
		}
	case "ArrowUp":
		if len(rows) > 0 {
			if u.row <= 0 {
				u.row = len(rows)
			}
			u.row--
		}
	case "ArrowLeft":
		if u.menu == 2 {
			u.menu, u.row = 1, 0
		}
	case "Enter", " ":
		if u.row >= 0 {
			p.mediaMenuPick(m, u.row)
		}
	case "Tab":
		u.menu = 0
		return false
	default:
		return true
	}
	// keep the highlighted row on show
	if m.audio && u.row >= 0 {
		if v, ok := p.menuView(m); ok {
			p.mediaMenuReveal(m, float64(u.row)*v.rowH, float64(u.row+1)*v.rowH)
		}
	} else if _, n, first, ok := p.menuGeo(m); ok && u.row >= 0 {
		if u.row < first {
			u.scroll = u.row
		} else if u.row >= first+n {
			u.scroll = u.row - n + 1
		}
	}
	m.touchUI()
	return true
}

// ---- accessibility ----

// MediaControl is one control of a media element's bar as assistive
// technology sees it.
type MediaControl struct {
	// Role is "button" or "slider".
	Role string
	// Name is the accessible name: play, pause, mute, unmute, enter full
	// screen, exit full screen, show more media controls, video time scrubber
	// (audio time scrubber for audio), volume.
	Name string
	// Value is the text of a slider's value: the time of the scrubber, the
	// percentage of the volume.
	Value string
	// Bounds are the control's box in client coordinates.
	Bounds Rect
	// Focused is set for the control that has the keyboard focus.
	Focused bool
	// Disabled is set while the element has no resource.
	Disabled bool
}

// MediaControls lists the controls the bar of a video or audio element shows,
// in the order of a video's tab stops (an audio element's timeline is its
// second stop on the keyboard but stays last here). It returns nil for an
// element with no controls attribute.
func (p *Page) MediaControls(id NodeID) []MediaControl {
	p.Layout()
	m := p.mediaWithControls(id)
	if m == nil {
		return nil
	}
	area, ok := p.mediaArea(id)
	if !ok {
		return nil
	}
	g := m.geo(area, true)
	g0 := m.geo(area, false)
	var out []MediaControl
	for _, k := range mediaTabOrder {
		if !g0.has[k] && !(k == mpVolume && g.hasVol) {
			continue
		}
		c := MediaControl{Role: "button", Bounds: g.rect[k], Disabled: m.player == nil && k != mpOverflow}
		c.Focused = p.in().focus == id && m.ui.focus == k
		switch k {
		case mpPlay:
			c.Name = "play"
			if !m.paused {
				c.Name = "pause"
			}
		case mpMute:
			c.Name = "mute"
			if m.muted {
				c.Name = "unmute"
			}
		case mpFullscreen:
			c.Name = "enter full screen"
			if m.fullscreen {
				c.Name = "exit full screen"
			}
		case mpOverflow:
			c.Name = "show more media controls"
		case mpVolume:
			c.Role, c.Name = "slider", "volume"
			c.Value = percentText(m.volume)
		case mpTimeline:
			c.Role = "slider"
			c.Name = "video time scrubber"
			if m.audio {
				c.Name = "audio time scrubber"
			}
			c.Value = m.timeLabel(true)
		}
		out = append(out, c)
	}
	return out
}

func percentText(v float64) string {
	return string(appendInt(nil, int(math.Round(v*100)))) + "%"
}

// PerformMediaControl does what a user does to a control of MediaControls: it
// presses a button by its name ("play", "pause", "mute", "unmute", "enter
// full screen", "exit full screen", "show more media controls") or sets a
// slider ("video time scrubber" takes seconds, "volume" a value from 0 to 1).
// It reports whether the control exists and took the action.
func (p *Page) PerformMediaControl(id NodeID, name string, value float64) bool {
	p.Layout()
	m := p.mediaWithControls(id)
	if m == nil {
		return false
	}
	for _, c := range p.MediaControls(id) {
		if c.Name != name || c.Disabled {
			continue
		}
		switch name {
		case "play":
			return m.Play() == nil
		case "pause":
			m.Pause()
		case "mute":
			m.SetMuted(true)
		case "unmute":
			m.SetMuted(false)
		case "enter full screen":
			_ = m.RequestFullscreen()
		case "exit full screen":
			_ = m.ExitFullscreen()
		case "show more media controls":
			p.mediaToggleMenu(m)
		case "volume":
			return m.SetVolume(value) == nil
		case "video time scrubber", "audio time scrubber":
			m.SetCurrentTime(value)
		}
		return true
	}
	return false
}

// mediaStyleFlush restyles when an element's state changed since the cascade
// last saw it. Layout calls it first, so a burst of state changes costs one
// restyle.
func (p *Page) mediaStyleFlush() {
	ms := p.media
	if ms == nil || !ms.styleStale {
		return
	}
	ms.styleStale = false
	p.restyleInteraction()
}

// mediaContext lists the media elements in each state for the style context,
// in creation order.
func (p *Page) mediaContext(ctx *onehtml.StyleContext) {
	ms := p.media
	if ms == nil || p.doc == nil {
		return
	}
	for _, m := range ms.list {
		n := p.DOMNode(m.id)
		if !n.Valid() {
			continue
		}
		b := m.styleBits()
		if b&1 != 0 {
			l := styleLists(ctx)
			l.Playing = append(l.Playing, n)
		}
		if b&2 != 0 {
			l := styleLists(ctx)
			l.Paused = append(l.Paused, n)
		}
		if b&4 != 0 {
			l := styleLists(ctx)
			l.Seeking = append(l.Seeking, n)
		}
		if b&8 != 0 {
			l := styleLists(ctx)
			l.Buffering = append(l.Buffering, n)
		}
		if b&16 != 0 {
			l := styleLists(ctx)
			l.Stalled = append(l.Stalled, n)
		}
		if b&32 != 0 {
			l := styleLists(ctx)
			l.Muted = append(l.Muted, n)
		}
		if b&64 != 0 {
			l := styleLists(ctx)
			l.VolumeLocked = append(l.VolumeLocked, n)
		}
	}
}
