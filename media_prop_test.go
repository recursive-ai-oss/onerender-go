package onerender

import (
	"fmt"
	"image/color"
	"math/rand"
	"testing"
)

// mediaOps drives one media element through a random run of host reports and
// element calls; the last write to each piece of state is what a page that
// only saw those writes must show.
type mediaFinal struct {
	mw, mh    int // the last metadata size
	hasMeta   bool
	dur       float64
	fw, fh    int // the last frame size, 0 for none
	frameTone uint8
	t         float64
	vol       float64
	muted     bool
	rate      float64
	paused    bool
}

const propMediaHTML = `<div style="display:flex;gap:4px"><video id=m src=a.mp4 controls style="width:320px"></video><span id=s>x</span></div><audio id=a src=a.mp3 controls></audio>`

func driveMedia(tb testing.TB, r *rand.Rand, p *Page, h *fakeMedia, steps int, relayout bool) mediaFinal {
	id := byID(tb, p, "m")
	m := p.MediaElement(id)
	sink := h.players[0].req.Sink
	f := mediaFinal{vol: 1, rate: 1, paused: true}
	sink.MetadataLoaded(60, 640, 360)
	sink.ReadyStateChanged(MediaHaveEnoughData)
	f.mw, f.mh, f.hasMeta, f.dur = 640, 360, true, 60
	for i := 0; i < steps; i++ {
		switch r.Intn(10) {
		case 0:
			w, hh := 1+r.Intn(500), 1+r.Intn(500)
			sink.MetadataLoaded(60, w, hh)
			f.mw, f.mh = w, hh
		case 1, 2:
			w, hh := 1+r.Intn(400), 1+r.Intn(400)
			tone := uint8(r.Intn(256))
			sink.FrameReady(MediaFrame{Image: frame(w, hh, colorOf(tone))})
			f.fw, f.fh, f.frameTone = w, hh, tone
		case 3:
			t := float64(r.Intn(600)) / 10
			sink.TimeUpdated(t)
			f.t = t
		case 4:
			v := float64(r.Intn(11)) / 10
			_ = m.SetVolume(v)
			f.vol = v
		case 5:
			f.muted = !f.muted
			m.SetMuted(f.muted)
		case 6:
			rate := []float64{0.5, 1, 1.5, 2}[r.Intn(4)]
			_ = m.SetPlaybackRate(rate)
			f.rate = rate
		case 7:
			_ = m.Play()
			f.paused = false
		case 8:
			m.Pause()
			f.paused = true
		case 9:
			if relayout {
				p.Layout()
				var l DisplayList
				_ = p.Paint(&l, PaintOptions{})
			}
		}
	}
	return f
}

func colorOf(tone uint8) color.NRGBA {
	return color.NRGBA{tone, 255 - tone, tone / 2, 255}
}

// snapshot is the geometry and display list of a page.
func snapshot(t *testing.T, p *Page) string {
	t.Helper()
	p.Layout()
	var out string
	tr := p.Tree()
	for n := NodeID(1); int(n) < tr.Len(); n++ {
		if tr.Kind(n) != NodeElement {
			continue
		}
		if r, ok := p.BoundingClientRect(n); ok {
			out += fmt.Sprintf("%d %s %v\n", n, tr.Tag(n), r)
		}
	}
	var l DisplayList
	if err := p.Paint(&l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		out += fmt.Sprintf("%d %v %#x %v\n", i, it.Kind, uint64(it.ID), it.Root)
	}
	return out
}

// Driving media state step by step, with layouts and paints in between,
// leaves the page as a page that was given only the final state.
func TestMediaIncrementalEqualsFresh(t *testing.T) {
	seeds := 60
	if testing.Short() {
		seeds = 12
	}
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		h1 := &fakeMedia{rate: true}
		p1 := newTestPage(t, propMediaHTML, 800, 600)
		p1.SetMediaHost(h1)
		fin := driveMedia(t, r, p1, h1, 40, true)
		got := snapshot(t, p1)

		h2 := &fakeMedia{rate: true}
		p2 := newTestPage(t, propMediaHTML, 800, 600)
		p2.SetMediaHost(h2)
		m2 := p2.MediaElement(byID(t, p2, "m"))
		s2 := h2.players[0].req.Sink
		s2.MetadataLoaded(fin.dur, fin.mw, fin.mh)
		s2.ReadyStateChanged(MediaHaveEnoughData)
		if fin.fw > 0 {
			s2.FrameReady(MediaFrame{Image: frame(fin.fw, fin.fh, colorOf(fin.frameTone))})
		}
		s2.TimeUpdated(fin.t)
		_ = m2.SetVolume(fin.vol)
		m2.SetMuted(fin.muted)
		_ = m2.SetPlaybackRate(fin.rate)
		if !fin.paused {
			_ = m2.Play()
		}
		want := snapshot(t, p2)
		if got != want {
			t.Fatalf("seed %d: incremental page differs from a fresh one\n--- incremental\n%s\n--- fresh\n%s", seed, got, want)
		}
	}
}

// A host that reports anything, in any order, cannot break the page: state
// stays in range, the display list stays balanced and nothing panics.
func FuzzMediaHost(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13})
	f.Add([]byte{14, 14, 3, 3, 9, 9, 7, 7, 8, 8, 12, 12})
	f.Fuzz(func(t *testing.T, data []byte) { mediaHostRun(t, data) })
}

func mediaHostRun(t *testing.T, data []byte) {
	{
		if len(data) > 200 {
			data = data[:200]
		}
		h := &fakeMedia{rate: true, pip: true}
		p := newTestPage(t, propMediaHTML, 800, 600)
		p.SetMediaHost(h)
		id := byID(t, p, "m")
		m := p.MediaElement(id)
		if len(h.players) == 0 {
			t.Fatal("no player")
		}
		sink := h.players[0].req.Sink
		for i := 0; i+1 < len(data); i += 2 {
			a, b := float64(data[i+1]), data[i+1]
			switch data[i] % 20 {
			case 0:
				sink.MetadataLoaded(a*3-100, int(b)*5-50, int(b)*4-50)
			case 1:
				sink.ReadyStateChanged(MediaReadyState(b % 8))
			case 2:
				sink.TimeUpdated(a - 20)
			case 3:
				sink.Seeked()
			case 4:
				sink.Ended()
			case 5:
				sink.FrameReady(MediaFrame{Image: frame(int(b)%40+1, int(b)%30+1, colorOf(b))})
			case 6:
				sink.Failed(MediaErrorCode(b%6), "x")
			case 7:
				sink.Stalled()
			case 8:
				_ = m.Play()
			case 9:
				m.Pause()
			case 10:
				m.SetCurrentTime(a - 50)
			case 11:
				_ = m.SetVolume(a/100 - 0.5)
			case 12:
				m.SetMuted(b%2 == 0)
			case 13:
				_ = m.SetPlaybackRate(a/10 - 3)
			case 14:
				p.Pointer(PointerInput{Action: PointerAction(b % 4), X: a * 4, Y: float64(data[i]) * 3})
			case 15:
				p.KeyDown(KeyInput{Key: []string{"Tab", " ", "Enter", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Escape", "Home", "End", "k", "m"}[int(b)%12]})
			case 16:
				p.Advance(a * 20)
			case 17:
				m.Load()
			case 18:
				if b%2 == 0 {
					_ = m.RequestFullscreen()
				} else {
					_ = m.ExitFullscreen()
				}
				sink.FullscreenChanged(b%2 == 0)
			case 19:
				p.PerformMediaControl(id, []string{"play", "pause", "mute", "unmute", "show more media controls", "video time scrubber", "volume"}[int(b)%7], a/100)
			}
			if len(h.players) > 0 {
				sink = h.players[len(h.players)-1].req.Sink
			}
			if m.ReadyState() > MediaHaveEnoughData || m.Volume() < 0 || m.Volume() > 1 || m.CurrentTime() < 0 || m.PlaybackRate() <= 0 {
				t.Fatalf("state out of range: %v ready %d vol %v time %v rate %v", m, m.ReadyState(), m.Volume(), m.CurrentTime(), m.PlaybackRate())
			}
		}
		var l DisplayList
		if err := p.Paint(&l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		var d DamageRegion
		p.PatchMedia(&l, &d)
	}
}
