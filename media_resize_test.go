package onerender

import "testing"

func TestMatchMediaFollowsResize(t *testing.T) {
	p := newTestPage(t, `<body><p>x</p></body>`, 1280, 800)
	wide, narrow, land := matchMedia(t, p, "(min-width: 600px)"), matchMedia(t, p, "(max-width: 500px)"), matchMedia(t, p, "(orientation: landscape)")
	var flips []string
	for name, w := range map[string]*MediaWatch{"wide": wide, "narrow": narrow, "landscape": land} {
		name := name
		w.OnChange(func(m bool) {
			s := name + "=false"
			if m {
				s = name + "=true"
			}
			flips = append(flips, s)
		})
	}
	if !wide.Matches() || narrow.Matches() || !land.Matches() {
		t.Fatal("answers at 1280x800")
	}
	p.Resize(400, 600, 1)
	if wide.Matches() || !narrow.Matches() || land.Matches() || len(flips) != 3 {
		t.Errorf("after resizing to 400x600: %v %v %v, flips %v", wide.Matches(), narrow.Matches(), land.Matches(), flips)
	}
	flips = nil
	p.Resize(400, 600, 2) // only the ratio changes: no flips
	p.Resize(1280, 800, 2)
	if len(flips) != 3 || !wide.Matches() {
		t.Errorf("after resizing back: %v", flips)
	}
}
