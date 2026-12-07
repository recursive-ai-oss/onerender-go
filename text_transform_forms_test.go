package onerender

import "testing"

func TestTransformTextLanguagesAndForms(t *testing.T) {
	for _, c := range []struct {
		name, in, want string
		x              xform
	}{
		{"greek upper drops accents", "ευφυΐα Νεράιδα ήσουν ή εγώ", "ΕΥΦΥΪΑ ΝΕΡΑΪΔΑ ΗΣΟΥΝ Ή ΕΓΩ", xform{t: TextTransformUppercase, lang: xlangGreek}},
		{"dutch ij", "ijsland ijsvogel", "IJsland IJsvogel", xform{t: TextTransformCapitalize, lang: xlangDutch}},
		{"final sigma", "ΟΔΥΣΣΕΥΣ Σ", "οδυσσευς σ", xform{t: TextTransformLowercase}},
		{"turkic upper", "i ı I İ", "İ I I İ", xform{t: TextTransformUppercase, lang: xlangTurkic}},
		{"dotted capital I", "İI", "i\u0307i", xform{t: TextTransformLowercase}},
		{"full-width", "A b~ ｶﾞ¥", "Ａ\u3000ｂ～\u3000カ\u3099￥", xform{forms: formFullWidth}},
		{"full-size-kana", "ぁっゃァヵｯ", "あつやアカﾂ", xform{forms: formFullSizeKana}},
		{"roman numerals", "ⅰⅰⅰ ⅰⅰ", "Ⅰⅰⅰ Ⅰⅰ", xform{t: TextTransformCapitalize}},
	} {
		p := false
		if got := transformText(c.in, c.x, &p, nil); got != c.want {
			t.Errorf("%s: %q -> %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestSegmentBreakBetweenWideCharacters(t *testing.T) {
	// CSS Text 3 section 4.1.2: no space is left where a line break sits
	// between wide characters or beside a zero width space.
	for _, c := range []struct{ in, want string }{
		{"一些\n中文", "一些中文"},
		{"一些 \n  中文", "一些中文"},
		{"一些\n\n\n中文", "一些中文"},
		{"一些\u200b\n中文", "一些\u200b中文"},
		{"一些\n한글", "一些 한글"},
		{"abc\ndef", "abc def"},
		{"一些\nabc", "一些 abc"},
	} {
		prev := false
		if got := string(collapseText(nil, c.in, WhiteSpaceCollapseCollapse, &prev)); got != c.want {
			t.Errorf("collapse(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestHangingSpacesAreLeftOutOfAlignment(t *testing.T) {
	// CSS Text 3 section 4.1.3: preserved spaces at a soft wrap hang, so a
	// right-aligned line ends at its last word, and so does an ideographic
	// space at the end of a collapsing line.
	p := newTestPage(t, `<style>body{margin:0}div{font:20px/1 "Liberation Mono";width:3ch;text-align:right}#a{white-space:pre-wrap}</style><div id=a>XX XX</div>`, 800, 600)
	r := p.TextRects(textChild(t, p, "a"))
	if len(r) < 2 || r[0].X < 11.9 || r[0].X > 12.1 {
		t.Errorf("first line text at %v, want it to start at 12 (the space hangs)", r)
	}
}
