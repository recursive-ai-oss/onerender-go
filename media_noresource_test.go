package onerender

import "testing"

// A media element that has no resource shows controls as browsers draw them:
// an audio box wide enough for the duration reads "0:00 / 0:00", the overflow
// button of an audio element is not dimmed while the rest are, and a video
// box shorter than the shade under its bar shows the bottom of the shade
// (the shade is clipped to the box, not squeezed into it).
func TestMediaControlsWithoutResource(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><audio controls style="width:300px"></audio><video controls style="width:200px;height:80px;display:block"></video>`, 400, 200)
	l := paintList(t, p)
	var label string
	var iconAlpha []float64
	var scrim *Item
	for i := range l.Items() {
		it := l.Item(i)
		switch {
		case it.Kind == ItemGlyphRun && it.Rect.Y < 54:
			label = l.RunOf(i).Text
		case it.Kind == ItemFillPath && it.Rect.Y < 54 && it.Paint.Kind == PaintSolid && it.Rect.Y > 10:
			iconAlpha = append(iconAlpha, float64(it.Paint.Color.A))
		case it.Kind == ItemFillRect && it.Paint.Kind != PaintSolid:
			scrim = it
		}
	}
	if label != "0:00 / 0:00" {
		t.Errorf("audio label %q, want \"0:00 / 0:00\"", label)
	}
	if n := len(iconAlpha); n < 3 {
		t.Fatalf("%d audio icons, want play, mute and overflow", n)
	} else {
		for i, a := range iconAlpha[:n-1] {
			if a > 0.31 {
				t.Errorf("icon %d alpha %v: the buttons of a resource-less audio element are dimmed", i, a)
			}
		}
		if a := iconAlpha[n-1]; a < 0.99 {
			t.Errorf("overflow icon alpha %v: it is never dimmed", a)
		}
	}
	if scrim == nil {
		t.Fatal("no shade under the video bar")
	}
	if scrim.Rect.H != mediaScrim || scrim.Rect.Y >= 54 {
		t.Errorf("shade %v: want %v px tall starting above the 80 px box (top 54)", scrim.Rect, float64(mediaScrim))
	}
	// Nothing of it lies outside the box: the shade sits under a clip of the
	// element's area.
	if scrim.Root.Y < 54-0.01 || scrim.Root.Y+scrim.Root.H > 134+0.01 {
		t.Errorf("shade ink %v leaves the box 54..134", scrim.Root)
	}
}
