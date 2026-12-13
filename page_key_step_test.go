package onerender

import "testing"

// A page key moves a scroller by its page fraction cut down to whole device
// pixels, so the content stays on the grid it was painted on.
func TestPageKeyStepIsWholeDevicePixels(t *testing.T) {
	const src = `<!doctype html><body style="margin:0"><div id=s tabindex=0 style="width:200px;height:500px;overflow:auto"><div style="height:3000px">x</div></div>`
	for _, c := range []struct {
		dpr  float64
		want float64
	}{{1, 437}, {2, 437.5}, {1.5, 656.0 / 1.5}} {
		p := dprPage(t, src, c.dpr)
		s := byID(t, p, "s")
		p.Focus(s, FocusOptions{})
		p.Layout()
		p.KeyDown(KeyInput{Key: "PageDown"})
		p.Layout()
		if _, y := p.ScrollOffset(s); y != c.want {
			t.Errorf("dpr %v: PageDown scrolled to %v, want %v", c.dpr, y, c.want)
		}
	}
}
