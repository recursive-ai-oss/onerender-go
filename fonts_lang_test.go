package onerender

import "testing"

// A paragraph whose text is shown at font-size 0 still has a line of text, so
// the margins around it do not collapse through it: the gap between its
// neighbours is the sum of two collapsed pairs, not one (CSS 2.2 section
// 8.3.1; only lines without text count as empty).
func TestZeroSizeTextKeepsMarginsApart(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;line-height:1.2"><p id=a style="margin:1em 0;font-size:16px">before</p><p style="margin:1em 0;font-size:0">zero</p><p id=b style="margin:1em 0;font-size:16px">after</p></body>`, 400, 400)
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if gap := b.Y - (a.Y + a.H); gap != 32 {
		t.Fatalf("gap between the paragraphs is %v, want 32", gap)
	}
}

func TestParseLangOverride(t *testing.T) {
	for in, want := range map[string]string{
		"normal":    "",
		`"TRK"`:     "TRK",
		`'DEU'`:     "DEU",
		`"trk"`:     "trk",
		`"TOOLONG"`: "",
		`""`:        "",
		`TRK`:       "",
	} {
		if got := parseLangOverride(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
	for _, c := range []struct {
		st   Style
		want string
	}{
		{Style{Lang: "en"}, "en"},
		{Style{Lang: "en", FontLangOverride: "TRK"}, "tr"},
		// A tag that names no known system keeps the element's language out.
		{Style{Lang: "en", FontLangOverride: "trk"}, ""},
	} {
		if got := shapeLanguage(&c.st); got != c.want {
			t.Errorf("%+v: got %q want %q", c.st, got, c.want)
		}
	}
}

// Hiragana and Katakana are one OpenType script, so text in both is shaped as
// one run and kerns across the change.
func TestKanaIsOneScript(t *testing.T) {
	if scriptOf('す') != scriptOf('ペ') {
		t.Error("hiragana and katakana differ")
	}
	if scriptOf('す') == scriptOf('a') {
		t.Error("kana and Latin share a script")
	}
}
