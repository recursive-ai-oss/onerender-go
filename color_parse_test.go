package onerender

import "testing"

// A length unit that needs a context inside a colour function is invalid,
// not a crash; contexts-free forms still parse.
func TestParseCSSColorRelativeUnits(t *testing.T) {
	for _, s := range []string{"lch(0em 0 0)", "lch(0ch 0 0)", "rgb(1rem 0 0)", "lch(1vw 0 0)", "LCh(0Ch ", "rgb(calc(1em) 0 0)", "lch(1e1ex 0 0)", `LCh(0\V0`, `lch(1\31 0 0)`, "lch(1é 0 0)", "lch(1-x 0 0)", `lch(1\65m 0 0)`} {
		if _, err := parseCSSColor(s); err == nil {
			t.Errorf("parseCSSColor(%q) accepted", s)
		}
	}
	for _, s := range []string{"red", "#12ab", "#1ch", "rgb(1 2 3 / .5)", "hsl(1.5turn 50% 50%)", "lch(50 1e1 20deg)", "color(display-p3 1 0 0)", "color(xyz-d50 .1 .2 .3)", "color-mix(in srgb, #12ab 50%, red)"} {
		if hasContextUnit(s) {
			t.Errorf("hasContextUnit(%q) = true", s)
		}
	}
	if c, err := parseCSSColor("lch(50 1e1 20deg)"); err != nil {
		t.Errorf("lch with an angle: %v", err)
	} else if c.String() == "" {
		t.Error("empty colour text")
	}
}
