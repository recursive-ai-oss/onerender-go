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

// FuzzG58Parsers feeds the transform-box and keyframe-selector readers
// arbitrary text: no panic, and the same answer twice.
func FuzzG58Parsers(f *testing.F) {
	f.Add("scale(2) translate(50%, 10px)", "25% 25%", "from, 50%, to")
	f.Add("translate(", "left", "")
	f.Add("translatex(1%)translatey(", "10px 1e999%", "101%")
	f.Fuzz(func(t *testing.T, xf, origin, sel string) {
		a := viewBoxTransform(xf, origin, 0, 0, 100, 50)
		if b := viewBoxTransform(xf, origin, 0, 0, 100, 50); a != b {
			t.Fatalf("not deterministic: %q vs %q", a, b)
		}
		o1, o2 := keyframeOffsets(sel), keyframeOffsets(sel)
		if len(o1) != len(o2) {
			t.Fatalf("not deterministic: %v vs %v", o1, o2)
		}
		for _, o := range o1 {
			if !(o >= 0 && o <= 1) {
				t.Fatalf("offset %v out of range", o)
			}
		}
	})
}
