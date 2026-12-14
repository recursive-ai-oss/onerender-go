package onerender

import "testing"

func TestAnimatedValue(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id="c" style="height:10px"></div><div id="p" style="color:#000"><span id="ch">text</span></div><div id="q" style="width:50px;height:10px"></div></body>`, 400, 300)
	c, par, ch, q := byID(t, p, "c"), byID(t, p, "p"), byID(t, p, "ch"), byID(t, p, "q")
	want := func(id NodeID, prop, val string) {
		t.Helper()
		got, ok := p.AnimatedValue(id, prop)
		if got != val || ok != (val != "") {
			t.Errorf("%s of %v: %q %v, want %q", prop, id, got, ok, val)
		}
	}
	want(c, "width", "")
	want(q, "width", "")
	timing := AnimationTiming{Duration: 1000, Fill: FillBoth}
	a, err := p.Animate(q, []Keyframe{{Values: map[string]string{"width": "50px"}}, {Values: map[string]string{"width": "150px"}}}, AnimateOptions{AnimationTiming: timing})
	if err != nil {
		t.Fatal(err)
	}
	_ = a.Pause()
	want(q, "width", "50px")
	_ = a.SetCurrentTime(250)
	want(q, "WIDTH", "75px")
	want(q, "height", "")
	_ = a.Finish()
	want(q, "width", "150px")
	b, _ := p.Animate(par, []Keyframe{{Values: map[string]string{"color": "rgb(255, 0, 0)"}}, {Values: map[string]string{"color": "rgb(0, 0, 255)"}}}, AnimateOptions{AnimationTiming: timing})
	_ = b.Pause()
	_ = b.SetCurrentTime(500)
	want(par, "color", "rgb(128, 0, 128)")
	want(ch, "color", "rgb(128, 0, 128)") // inherited from the animated parent
	want(par, "width", "")
	a.Cancel()
	want(q, "width", "")
}
