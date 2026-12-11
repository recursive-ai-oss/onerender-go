package onerender

import "testing"

// A colour too dark to show a darker shade is lightened instead; "too dark"
// follows the luminance weights of Rec. 709 on the squared channels: a pure
// blue of 120 is dark, a pure green of 40 is not (observed in browsers).
func TestBevelShadesDarkThreshold(t *testing.T) {
	cases := []struct {
		c        Color
		lightens bool
	}{
		{rgb8(0, 0, 120), true},
		{rgb8(0, 40, 0), false},
		{rgb8(0, 0, 0), true},
		{rgb8(0, 0, 130), false},
	}
	for _, c := range cases {
		light, dark := BorderShades(c.c)
		lightened := dark.B > c.c.B || dark.G > c.c.G || dark.R > c.c.R
		if lightened != c.lightens {
			t.Errorf("%v: dark shade %v, lightened=%v want %v (light %v)", c.c, dark, lightened, c.lightens, light)
		}
	}
}
