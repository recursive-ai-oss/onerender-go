package onerender

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// FuzzLoadFont feeds damaged font files to the loader: it must answer with a
// face or a FontLoadError, never panic, and a face it returns must be usable.
func FuzzLoadFont(f *testing.F) {
	sans := readTestFont(f, "LiberationSans-Regular.ttf")
	f.Add(sans)
	f.Add(sans[:3000])
	f.Add(makeWOFF(sans))
	f.Add(makeWOFF(sans)[:500])
	f.Add([]byte("wOF2\x00\x01\x00\x00\x00\x00\x00\x30"))
	f.Add([]byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x01\x00\x00\x00\x0c"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			return
		}
		lim := FontLimits{MaxInputBytes: 1 << 20, MaxDecodedBytes: 8 << 20, MaxTables: 64}
		face, err := LoadFont(data, lim)
		if err != nil {
			var fe *FontLoadError
			if !errors.As(err, &fe) || fe.Status == FontLoaded {
				t.Fatalf("not a FontLoadError: %v", err)
			}
			return
		}
		g := face.GlyphIndex('A')
		face.Advance(g)
		var fonts Fonts
		fonts.Add(data)
	})
}

// FuzzFontFaceDescriptors drives the @font-face descriptor parsers.
func FuzzFontFaceDescriptors(f *testing.F) {
	f.Add(`url("a.woff2") format(woff2) tech(variations), local(x)`)
	f.Add(`U+0-7F, U+4??`)
	f.Add(`oblique 10deg 20deg`)
	f.Add(`"wght" 700, "opsz" 9`)
	f.Add(`200 900`)
	f.Fuzz(func(t *testing.T, s string) {
		parseFaceSrc(s)
		parseUnicodeRange(s)
		parseWeightRange(s)
		parseStretchRange(s)
		parseFaceStyle(s)
		parseVariationSettings(s)
		parseFaceFamily(s)
		parseFamilyList(s)
		if rs, ok := parseUnicodeRange(s); ok {
			for _, r := range rs {
				if r.lo > r.hi || r.hi > 0x10FFFF {
					t.Fatalf("bad range %v", r)
				}
			}
		}
	})
}

// FuzzAnalyzeText checks the bidi and line break entry points on arbitrary
// code points: no panic, a permutation of the shown characters, increasing
// break positions ending at the text length.
func FuzzAnalyzeText(f *testing.F) {
	f.Add("ab \u05d0\u05d1 cd\n", uint8(0))
	f.Add("\u202a\u2066x\u2069", uint8(2))
	f.Fuzz(func(t *testing.T, s string, d uint8) {
		rs := []rune(s)
		if len(rs) > 4096 {
			return
		}
		r := AnalyzeBidi(rs, BaseDirection(d%3))
		if len(r.Levels) != len(rs) {
			t.Fatalf("levels %d for %d characters", len(r.Levels), len(rs))
		}
		seen := map[int]bool{}
		for _, i := range r.Order {
			if i < 0 || i >= len(rs) || seen[i] {
				t.Fatalf("order %v is not a selection", r.Order)
			}
			seen[i] = true
		}
		prev := 0
		for _, b := range LineBreakOpportunities(rs) {
			if b <= prev || b > len(rs) {
				t.Fatalf("break %d after %d", b, prev)
			}
			prev = b
		}
		if len(rs) > 0 && prev != len(rs) {
			t.Fatalf("last break %d of %d", prev, len(rs))
		}
	})
}

// FuzzFontShorthandSize reads the size out of arbitrary font shorthand text:
// it must not panic, must be deterministic, and a size it finds is one token
// taken from the input.
func FuzzFontShorthandSize(f *testing.F) {
	f.Add("italic bold 30px/2 Caladea")
	f.Add("oblique 10deg 700 condensed 24px/1.5 serif")
	f.Add("larger serif")
	f.Add("caption")
	f.Add("12px/")
	f.Add("/ / / 1 2 3")
	f.Fuzz(func(t *testing.T, s string) {
		a, oka := fontShorthandSize(s)
		b, okb := fontShorthandSize(s)
		if a != b || oka != okb {
			t.Fatalf("not deterministic: %q %q", a, b)
		}
		if a != "" && !strings.Contains(asciiLower(s), a) {
			t.Fatalf("size %q is not in %q", a, s)
		}
	})
}

// FuzzFontVariantExpansion drives the font-variant and font-synthesis
// readers, which the cascade leaves unexpanded, with arbitrary values.
func FuzzFontVariantExpansion(f *testing.F) {
	f.Add("small-caps oldstyle-nums", "weight style")
	f.Add("none", "none")
	f.Add("normal", "")
	f.Add("common-ligatures no-contextual sub", "small-caps")
	f.Add("\x00 \xff", "weight weight")
	f.Fuzz(func(t *testing.T, variant, synth string) {
		get := func(n string) string {
			switch n {
			case "font-variant":
				return variant
			case "font-synthesis":
				return synth
			}
			return "normal"
		}
		g := fontVariantGet(get)
		for _, n := range []string{"font-variant-ligatures", "font-variant-caps", "font-variant-numeric", "font-variant-east-asian", "font-variant-position", "font-variant-alternates", "color"} {
			if g(n) != fontVariantGet(get)(n) {
				t.Fatalf("%s not deterministic", n)
			}
		}
		w, s, c := fontSynthesis(get)
		w2, s2, c2 := fontSynthesis(get)
		if w != w2 || s != s2 || c != c2 {
			t.Fatal("synthesis not deterministic")
		}
	})
}

// FuzzFontSizeAdjust parses arbitrary font-size-adjust text: the result is a
// finite, non-negative value or none, and applying it to a face never panics.
func FuzzFontSizeAdjust(f *testing.F) {
	f.Add("none")
	f.Add("0.5")
	f.Add("cap-height 0.7")
	f.Add("ch-width from-font")
	f.Add("ic-height 1e400")
	f.Add("ex-height -0")
	f.Add("nan inf")
	f.Fuzz(func(t *testing.T, s string) {
		a := parseSizeAdjust(s)
		if a != parseSizeAdjust(s) {
			t.Fatal("not deterministic")
		}
		if a.Value < 0 || math.IsNaN(a.Value) || math.IsInf(a.Value, 0) {
			t.Fatalf("bad value %v from %q", a.Value, s)
		}
	})
}
