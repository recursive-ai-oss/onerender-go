package onerender

import "testing"

func TestAutoDecorationThicknessIsATenthOfTheFontSize(t *testing.T) {
	// text-decoration-thickness: auto is left to the UA (CSS Text Decoration
	// 3 section 2.2). Browsers draw a tenth of the font size cut to whole
	// pixels: 1px at 15px, 3px at 30px.
	for _, c := range []struct {
		size string
		want float64
	}{{"15px", 1}, {"30px", 3}} {
		p := newTestPage(t, `<style>body{margin:0;font:`+c.size+` "Liberation Sans"}</style><p style="margin:0;text-decoration:underline">HHH</p>`, 400, 200)
		seen := false
		for _, it := range paintKinds(t, p) {
			if it.Kind == ItemFillRect && it.Rect.H < 5 && it.Rect.W > 10 {
				seen = true
				if !near(it.Rect.H, c.want) {
					t.Errorf("%s underline is %vpx thick, want %v", c.size, it.Rect.H, c.want)
				}
			}
		}
		if !seen {
			t.Errorf("%s: no underline fill", c.size)
		}
	}
}

func TestFontMetricsRoundToDevicePixels(t *testing.T) {
	// Browsers lay out in device pixels, so at a scale factor of 2 the
	// 21.72px ascent of 24px Liberation Sans is 43 device pixels (21.5px).
	p := NewPage(Options{Width: 200, Height: 100, DevicePixelRatio: 2, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, `<style>body{margin:0;font:24px "Liberation Sans"}</style><p id=a style="margin:0">H</p>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	// ascent 43 + descent 10 + line gap 2 device pixels
	wantRect(t, p, "a", 0, 0, 200, 27.5)
}
