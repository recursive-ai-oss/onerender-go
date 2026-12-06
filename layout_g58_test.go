package onerender

import (
	"strings"
	"testing"
)

// transform-box: view-box resolves the percentages of the transform and of
// the transform-origin against the nearest SVG viewport (CSS Transforms 1
// section 6), written out in user units around the resolved origin.
func TestSVGTransformBoxViewBox(t *testing.T) {
	_, l := paintPage(t, `<style>rect{transform-box:view-box}#a{transform-origin:25% 25%;transform:scale(2)}#b{transform:translate(50%,0)}</style>
<svg width="200" height="100" viewBox="10 20 400 200"><rect id="a" width="5" height="5"/><rect id="b" width="5" height="5"/></svg>`)
	ms := svgMarkups(l)
	if len(ms) != 1 {
		t.Fatalf("%d SVG items", len(ms))
	}
	for _, want := range []string{`transform="translate(110 70) scale(2) translate(-110 -70)"`, `transform="translate(10 20) translate(200,0) translate(-10 -20)"`} {
		if !strings.Contains(ms[0], want) {
			t.Errorf("markup lacks %q:\n%s", want, ms[0])
		}
	}
}
