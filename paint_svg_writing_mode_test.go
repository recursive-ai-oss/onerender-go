package onerender

import (
	"strings"
	"testing"
)

// The SVG 1.1 writing-mode values are aliases (SVG 2 section 11.7.2) that the
// style engine does not parse; the markup handed to the SVG renderer carries
// the alias they stand for.
func TestSVGLegacyWritingModeIsHandedOnAsAlias(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"tb", "writing-mode:vertical-rl"},
		{"tb-rl", "writing-mode:vertical-rl"},
		{"rl-tb", "writing-mode:horizontal-tb"},
		{"lr", "writing-mode:horizontal-tb"},
	} {
		m := paintedSVGMarkup(t, `<svg width=100 height=100><text x=5 y=5 style="writing-mode: `+c.in+`; fill: blue">ab</text></svg>`)
		if len(m) != 1 || !strings.Contains(m[0], c.want) {
			t.Errorf("%s: markup %v lacks %s", c.in, m, c.want)
		}
	}
}

// Writing mode and direction of an element reach the SVG renderer even when a
// rule or the style attribute also sets other properties on it, and an svg
// that leaves them initial carries none.
func TestSVGWritingModeAndDirectionAreHandedOn(t *testing.T) {
	m := paintedSVGMarkup(t, `<svg width=100 height=100 style="writing-mode: vertical-rl"><text x=5 y=5 style="direction: rtl; fill: blue">ab</text></svg>`)
	if len(m) != 1 || !strings.Contains(m[0], "writing-mode:vertical-rl") || !strings.Contains(m[0], "direction:rtl") {
		t.Errorf("markup %v", m)
	}
	m = paintedSVGMarkup(t, `<svg width=100 height=100><text x=5 y=5>ab</text></svg>`)
	if len(m) != 1 || strings.Contains(m[0], "writing-mode") || strings.Contains(m[0], "direction") || strings.Contains(m[0], "text-orientation") {
		t.Errorf("initial values written: %v", m)
	}
}
