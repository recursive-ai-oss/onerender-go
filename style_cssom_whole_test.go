package onerender

import "testing"

// Reading a longhand of text-box, position-try, offset or mask-border through
// the CSSOM gives what the shorthand declared last set it to.
func TestResolvedLonghandsOfWholeShorthands(t *testing.T) {
	cases := []struct {
		css  string
		want map[string]string
	}{
		{"text-box: trim-both cap alphabetic", map[string]string{"text-box-trim": "trim-both", "text-box-edge": "cap alphabetic"}},
		{"text-box: trim-start", map[string]string{"text-box-trim": "trim-start", "text-box-edge": "auto"}},
		{"text-box-trim: trim-end; text-box: normal", map[string]string{"text-box-trim": "none", "text-box-edge": "auto"}},
		{"text-box: trim-both; text-box-trim: trim-end", map[string]string{"text-box-trim": "trim-end"}},
		{"position-try: most-width flip-block", map[string]string{"position-try-order": "most-width", "position-try-fallbacks": "flip-block"}},
		{"position-try: flip-inline", map[string]string{"position-try-order": "normal", "position-try-fallbacks": "flip-inline"}},
		{"position-try: none", map[string]string{"position-try-order": "normal", "position-try-fallbacks": "none"}},
		{"offset: 10px 20px", map[string]string{"offset-position": "10px 20px", "offset-path": "none", "offset-distance": "0"}},
		{"offset: none", map[string]string{"offset-path": "none", "offset-position": "normal"}},
		{"offset: top ray(45deg) 30px auto / 5px 6px", map[string]string{"offset-position": "top", "offset-path": "ray(45deg)", "offset-distance": "30px", "offset-rotate": "auto", "offset-anchor": "5px 6px"}},
		{"mask-border: none", map[string]string{"mask-border-source": "none", "mask-border-slice": "0", "mask-border-repeat": "stretch"}},
		{"mask-border: url(a.png) 5 / 3 / 2 round alpha", map[string]string{"mask-border-slice": "5", "mask-border-width": "3", "mask-border-outset": "2", "mask-border-repeat": "round", "mask-border-mode": "alpha"}},
		{"mask-border: 10% 20 fill space luminance", map[string]string{"mask-border-slice": "10% 20 fill", "mask-border-repeat": "space", "mask-border-mode": "luminance", "mask-border-source": "none"}},
	}
	for _, c := range cases {
		p := NewPage(Options{Width: 360, Height: 100, Fonts: loadTestFonts(t)})
		if err := p.LoadDocument(parseHTML(t, `<body><div id=x style="`+c.css+`">hi</div>`)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		x := byID(t, p, "x")
		for name, want := range c.want {
			if got, ok := p.ResolvedValue(x, "", name); !ok || got != want {
				t.Errorf("%q: %s = %q (%v), want %q", c.css, name, got, ok, want)
			}
		}
	}
}
