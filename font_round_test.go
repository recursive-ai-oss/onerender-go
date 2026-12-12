package onerender

import (
	"os"
	"path/filepath"
	"testing"
)

func sansFonts(t *testing.T) *Fonts {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "fonts", "LiberationSans-Regular.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	f := &Fonts{}
	if _, err := f.Add(b); err != nil {
		t.Fatal(err)
	}
	return f
}

func lineHeights(t *testing.T, f *Fonts, theme FormTheme, body string, ids ...string) []float64 {
	t.Helper()
	p := NewPage(Options{Width: 400, Height: 300, Fonts: f, FormTheme: theme})
	if err := p.LoadDocument(parseHTML(t, `<html><body style="margin:0;font-family:Liberation Sans">`+body)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	var out []float64
	for _, id := range ids {
		r, _ := p.BoundingClientRect(byID(t, p, id))
		out = append(out, r.H)
	}
	return out
}

// With rounding up, ascent, descent and line gap each take the next whole px:
// a 16px line of Arial-metric text is 20px, a 12px one 15px. Off, the lines
// are what they were.
func TestRoundLineMetricsUp(t *testing.T) {
	body := `<p id=a style="margin:0;font-size:16px">Hamburg</p><p id=b style="margin:0;font-size:12px">Hamburg</p><p id=c style="margin:0;font-size:16px">x<input id=i></p>`
	f := sansFonts(t)
	off := lineHeights(t, f, FormThemeDesktop, body, "a", "b")
	if off[0] != 18 || off[1] != 14 {
		t.Errorf("default lines %v, want [18 14]", off)
	}
	if f.RoundLineMetricsUp() {
		t.Error("RoundLineMetricsUp is on by default")
	}
	f.SetRoundLineMetricsUp(true)
	on := lineHeights(t, f, FormThemeDesktop, body, "a", "b")
	if on[0] != 20 || on[1] != 15 {
		t.Errorf("rounded-up lines %v, want [20 15]", on)
	}
	// A 20px field whose baseline is 14px from its top, beside 16px text: the
	// text's ascent of 15.5px (with half the line gap) over the field's 14px
	// and the field's 6px under the text's 4.5px make a line of 21.5px.
	if c := lineHeights(t, f, FormThemeIOS, body, "c"); c[0] != 21.5 {
		t.Errorf("line beside a 20px input is %v, want 21.5", c[0])
	}
	f.SetRoundLineMetricsUp(false)
	if again := lineHeights(t, f, FormThemeDesktop, body, "a", "b"); again[0] != 18 || again[1] != 14 {
		t.Errorf("after switching off %v, want [18 14]", again)
	}
}

// -apple-system and BlinkMacSystemFont are the same stand-in as system-ui.
func TestAppleSystemFontNames(t *testing.T) {
	f := loadTestFonts(t)
	w := func(fam string) float64 {
		p := NewPage(Options{Width: 400, Height: 300, Fonts: f})
		if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><span id=s style="font:20px `+fam+`">Hamburgefonstiv</span>`)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		r, _ := p.BoundingClientRect(byID(t, p, "s"))
		return r.W
	}
	ref := w("system-ui")
	for _, fam := range []string{"-apple-system", "BlinkMacSystemFont", "-APPLE-system, serif", "'Segoe UI', BlinkMacSystemFont"} {
		if got := w(fam); got != ref {
			t.Errorf("%s is %v wide, system-ui %v", fam, got, ref)
		}
	}
	if w("serif") == ref {
		t.Error("the check cannot tell the stand-in from the serif face")
	}
}
