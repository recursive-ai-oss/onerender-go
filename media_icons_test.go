package onerender

import (
	"math"
	"testing"
)

// Every control glyph parses and stays inside its 24-unit grid.
func TestMediaIconOutlinesStayOnGrid(t *testing.T) {
	for name, o := range map[string]*iconOutline{
		"volume up": &iconVolumeUp, "volume down": &iconVolumeDown, "volume off": &iconVolumeOff,
		"fullscreen": &iconFullscreen, "fullscreen exit": &iconFullscreenExit, "pause": &iconPause, "speed": &iconSpeed,
	} {
		if len(o.verbs) == 0 {
			t.Errorf("%s: empty outline", name)
		}
		var b PathBuilder
		o.emit(&b, 12, 12, 1)
		if len(b.P.Verbs) != len(o.verbs) {
			t.Errorf("%s: %d verbs emitted for %d", name, len(b.P.Verbs), len(o.verbs))
		}
		for i, v := range b.P.Coords {
			if v < -0.01 || v > 24.01 || math.IsNaN(v) {
				t.Errorf("%s: coordinate %d is %v, outside the grid", name, i, v)
			}
		}
	}
}

// An audio element's volume pill holds the mute button at its end, and the
// timeline stops where the pill starts.
func TestMediaAudioVolumePillHoldsMuteButton(t *testing.T) {
	m := &MediaElement{audio: true}
	area := Rect{8, 8, 300, 54}
	closed := m.geo(area, false)
	open := m.geo(area, true)
	mute := open.rect[mpMute]
	if mute != closed.rect[mpMute] {
		t.Errorf("the mute button moved from %v to %v when the pill opened", closed.rect[mpMute], mute)
	}
	if p := open.pill; !(p.X < mute.X && p.X+p.W >= mute.X+mute.W && p.W == 100) {
		t.Errorf("pill %v does not end with the mute button %v", p, mute)
	}
	if tl := open.rect[mpTimeline]; tl.X+tl.W != open.pill.X {
		t.Errorf("timeline ends at %v, pill starts at %v", tl.X+tl.W, open.pill.X)
	}
	if got := open.at(mute.X+mute.W/2, mute.Y+mute.H/2); got != mpMute {
		t.Errorf("a point on the mute button hits part %v", got)
	}
	if got := open.at(open.vol.X+5, open.vol.Y); got != mpVolume {
		t.Errorf("a point on the slider hits part %v", got)
	}
}

// The focus ring of a video's timeline bulges over the thumb: its outline
// passes the top edge twice and stays closed.
func TestMediaTimelineOutlineBulgesOverThumb(t *testing.T) {
	var b PathBuilder
	timelineOutline(&b, Rect{9, 75, 150, 22}, 3, 30, 76, 5, 0)
	minY := math.Inf(1)
	for i := 1; i < len(b.P.Coords); i += 2 {
		minY = math.Min(minY, b.P.Coords[i])
	}
	if minY > 71.01 || minY < 70.9 {
		t.Errorf("the bulge reaches y=%v, want about 71 (five above the thumb's middle)", minY)
	}
	if last := b.P.Verbs[len(b.P.Verbs)-1]; last != VerbClose {
		t.Errorf("outline ends with verb %v, want close", last)
	}
}
