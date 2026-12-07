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
		{"full case mapping", "Straße ǆ ﬁsh", "STRASSE Ǆ FISH", xform{t: TextTransformUppercase}},
		{"lithuanian lower", "\u00CC \u00CD \u0128 I\u0300 J\u0301 \u012E\u0303 IX", "i\u0307\u0300 i\u0307\u0301 i\u0307\u0303 i\u0307\u0300 j\u0307\u0301 \u012F\u0307\u0303 ix", xform{t: TextTransformLowercase, lang: xlangLithuanian}},
		{"lithuanian upper", "i\u0307\u0301", "I\u0301", xform{t: TextTransformUppercase, lang: xlangLithuanian}},
		{"unicode 15 kana", "\U0001B132\U0001B167", "\u3053\u30F3", xform{forms: formFullSizeKana}},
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

// full-width converts the spaces that remain after white space processing,
// not the ones that collapse away (CSS Text 3 section 2.1).
func TestFullWidthLeavesCollapsedSpacesAlone(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/1 Arial"><div id=d style="width:max-content">x<span style="text-transform:full-width">   </span>x</div>`, 800, 600)
	q := newTestPage(t, `<body style="margin:0;font:20px/1 Arial"><div id=d style="width:max-content">x<span style="text-transform:full-width">&#x3000;</span>x</div>`, 800, 600)
	if a, b := rectOf(t, p, "d").W, rectOf(t, q, "d").W; !near(a, b) {
		t.Errorf("collapsed spaces give %v wide, one ideographic space gives %v", a, b)
	}
}

// The marker of a list item does not inherit the item's text-transform (CSS
// Lists 3 section 3.1.2); an author rule on ::marker still applies.
func TestMarkerIgnoresListItemTextTransform(t *testing.T) {
	p := newTestPage(t, `<style>li{text-transform:uppercase;list-style-position:inside}#b::marker{text-transform:uppercase}</style><ol><li id=a style="list-style-type:lower-roman">x</li><li id=b style="list-style-type:lower-roman">x</li></ol>`, 800, 600)
	var words [2]string
	for i, id := range []string{"a", "b"} {
		v, _ := p.ResolvedValue(byID(t, p, id), "::marker", "text-transform")
		words[i] = v
	}
	if words[0] != "none" || words[1] != "uppercase" {
		t.Errorf("marker text-transform = %q and %q, want none and uppercase", words[0], words[1])
	}
}

// capitalize starts a new word after a forced line break.
func TestCapitalizeAfterLineBreak(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/1 Arial;letter-spacing:2px"><div id=a style="width:max-content"><span style="text-transform:capitalize">i ask<br />questions</span></div><div id=b style="width:max-content">I Ask<br />Questions</div>`, 800, 600)
	if a, b := rectOf(t, p, "a").W, rectOf(t, p, "b").W; !near(a, b) {
		t.Errorf("capitalized text is %v wide, the same text typed capitalized %v", a, b)
	}
}
