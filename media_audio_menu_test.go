package onerender

import (
	"math"
	"testing"
)

// An audio element's overflow menu, as observed in Chrome: its panel ends 15 px
// above the bottom of the pill and is as tall as its rows up to 250 px; the
// speed list opens with the current rate in the middle and scrolls by pixels
// with the wheel.
func TestAudioMenuPanelAndWheel(t *testing.T) {
	h := &fakeMedia{rate: true}
	p, id := mediaElPage(t, `<div style="height:280px"></div><audio id=m src=a.mp3 controls style="display:block;margin-left:8px"></audio>`, h)
	m := p.MediaElement(id)
	r := rectOf(t, p, "m") // 300 x 54 at (8, 280)
	click(p, r.X+r.W-16, r.Y+27)
	if m.ui.menu != 1 {
		t.Fatal("the overflow button opened no menu")
	}
	v, ok := p.menuView(m)
	if !ok || v.panel.H != 46 || math.Abs(v.panel.Y+v.panel.H-(r.Y+r.H-15)) > 1e-9 || v.panel.W != 200 || v.panel.X+v.panel.W != r.X+r.W-14 {
		t.Fatalf("entries panel %+v, want 200 x 46 ending 15 px above the pill's bottom", v.panel)
	}
	// The one entry opens the speed list: 9 rows of 48 px, capped at 250.
	click(p, v.panel.X+10, v.panel.Y+10)
	if m.ui.menu != 2 {
		t.Fatal("speed list closed")
	}
	v, _ = p.menuView(m)
	if v.panel.H != 250 || v.rowH != 48 || v.total != 9*48 || math.Abs(v.panel.Y+v.panel.H-(r.Y+r.H-15)) > 1e-9 {
		t.Fatalf("speed list %+v", v)
	}
	// Normal (row 4) is centred: its middle is the panel's.
	if mid := v.panel.Y + 4.5*48 - v.off; math.Abs(mid-(v.panel.Y+v.panel.H/2)) > 1e-9 {
		t.Fatalf("the current rate is at %v, the panel's middle is %v", mid, v.panel.Y+v.panel.H/2)
	}
	// A wheel over the panel scrolls it by the turn's pixels and not the page.
	before := v.off
	x, y := v.panel.X+50, v.panel.Y+50
	p.Wheel(WheelInput{X: x, Y: y, DY: 30})
	if v, _ = p.menuView(m); v.off != before+30 {
		t.Fatalf("wheel moved the list from %v to %v, want +30", before, v.off)
	}
	p.Wheel(WheelInput{X: x, Y: y, DY: 5000})
	if v, _ = p.menuView(m); v.off != v.total-v.panel.H {
		t.Fatalf("wheel stopped at %v, want the end %v", v.off, v.total-v.panel.H)
	}
	p.Wheel(WheelInput{X: x, Y: y, DY: -9000})
	if v, _ = p.menuView(m); v.off != 0 {
		t.Fatalf("wheel stopped at %v, want the top", v.off)
	}
	if _, sy := p.ScrollOffset(NodeDocument); sy != 0 || p.scrollY != 0 {
		t.Fatalf("the page scrolled to %v", p.scrollY)
	}
	// A row at the panel's edge is picked by its visible part: scrolled to the top
	// the second row below the header is 0.5.
	click(p, v.panel.X+10, v.panel.Y+48*2+10)
	if m.PlaybackRate() != 0.5 || m.ui.menu != 0 {
		t.Fatalf("rate %v menu %v", m.PlaybackRate(), m.ui.menu)
	}
}

// A turn of the wheel over a video's open speed list scrolls the list by rows.
func TestVideoMenuWheel(t *testing.T) {
	h := &fakeMedia{rate: true}
	p, id := mediaElPage(t, `<video id=m src=a.mp4 controls style="display:block;width:400px;height:200px"></video>`, h)
	m := p.MediaElement(id)
	click(p, 400-24, 152)
	panel, _, _, _ := p.menuGeo(m)
	click(p, panel.X+10, panel.Y+10)
	if m.ui.menu != 2 {
		t.Fatal("speed list closed")
	}
	panel, rows, first, _ := p.menuGeo(m)
	if rows >= 9 {
		t.Skip("the whole list shows")
	}
	p.Wheel(WheelInput{X: panel.X + 50, Y: panel.Y + 20, DY: 46})
	if _, _, f2, _ := p.menuGeo(m); f2 != first+1 {
		t.Fatalf("first row %d -> %d, want one row down", first, f2)
	}
}
