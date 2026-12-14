package onerender

import "testing"

const (
	svg400x400 = `data:image/svg+xml,%3Csvg%20xmlns%3D%27http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%27%20width%3D%27400%27%20height%3D%27400%27%3E%3C%2Fsvg%3E`
	svg300x200 = `data:image/svg+xml,%3Csvg%20xmlns%3D%27http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%27%20width%3D%27300%27%20height%3D%27200%27%3E%3C%2Fsvg%3E`
)

// A cross-fade() given as content makes a box of the images' mean natural
// size, weighted by their shares; a colour takes no part in the size (CSS
// Images 4 section 2.6.2).
func TestCrossFadeContentNaturalSize(t *testing.T) {
	p := newTestPage(t, `<style>span{display:flex;width:max-content}
#a::before{content:cross-fade(75% url(`+svg400x400+`), 25% url(`+svg300x200+`))}
#b::before{content:cross-fade(37.5% url(`+svg400x400+`), 12.5% url(`+svg300x200+`), green)}
#c::before{content:cross-fade(red, blue)}</style>
<body style="margin:0"><div><span id=a></span></div><div><span id=b></span></div><div><span id=c></span></div></body>`, 800, 600)
	for _, c := range []struct {
		id   string
		w, h float64
	}{{"a", 375, 350}, {"b", 375, 350}, {"c", 300, 150}} {
		r := rectOf(t, p, c.id)
		if r.W != c.w || r.H != c.h {
			t.Errorf("%s = %vx%v, want %vx%v", c.id, r.W, r.H, c.w, c.h)
		}
	}
}
