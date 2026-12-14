package onerender

import "testing"

func TestAnimatedValue(t *testing.T) {
	p := newTestPage(t, `<head><style>
@keyframes grow{from{width:50px}to{width:150px}}
@keyframes tint{from{color:rgb(255,0,0)}to{color:rgb(0,0,255)}}
#a{height:10px;animation:grow 1s -0.25s paused both}
#b{animation:tint 1s -0.5s paused both}
#c{width:20px}
</style></head><body><div id="a"></div><div id="b"><span id="s">x</span></div><div id="c"></div></body>`, 400, 300)
	a, b, s, c := byID(t, p, "a"), byID(t, p, "b"), byID(t, p, "s"), byID(t, p, "c")
	p.SetTime(16)
	for _, tc := range []struct {
		id         NodeID
		prop, want string
	}{
		{a, "width", "75px"}, {a, "WIDTH", "75px"}, {a, "height", ""}, {b, "color", "rgb(128, 0, 128)"},
		{s, "color", "rgb(128, 0, 128)"}, {b, "width", ""}, {c, "width", ""}, {c, "nosuch", ""},
	} {
		got, ok := p.AnimatedValue(tc.id, tc.prop)
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("%s of %v: %q %v, want %q", tc.prop, tc.id, got, ok, tc.want)
		}
	}
}
