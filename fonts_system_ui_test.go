package onerender

import (
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/onefont"
)

// system-ui follows the language: for Japanese it brings the regional
// ideographic face in right after the Latin interface font, and for text in
// another language it adds nothing.
func TestSystemUIFollowsLanguage(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "fonts", "LiberationSans-Regular.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	f := &Fonts{}
	if err := f.AddFace(b, FaceOptions{Family: "Liberation Sans"}); err != nil {
		t.Fatal(err)
	}
	if err := f.AddFace(b, FaceOptions{Family: "Noto Sans CJK JP"}); err != nil {
		t.Fatal(err)
	}
	has := func(lang string) bool {
		st := NewStyle()
		st.FontFamily = []string{"system-ui"}
		st.Lang = lang
		c := newFontSet(f).resolve(st)
		return c.nlist == 2
	}
	if !has("ja") {
		t.Error("lang=ja: system-ui did not add the Japanese face to the list")
	}
	if has("en") {
		t.Error("lang=en: system-ui added a CJK face")
	}
}

// Languages with their own OpenType language system reach the shaper for
// Latin text too, so Turkish text can drop the ligatures its font defines for
// English, and a run does not continue across a change of such a language.
func TestLanguageSelectsFormsForLatin(t *testing.T) {
	for tag, want := range map[string]bool{"tr": true, "TR": true, "tr-TR": true, "az": true, "en": false, "en-US": false, "de": false, "": false, "t": false, "tur-x": false} {
		if got := langSelectsForms(tag); got != want {
			t.Errorf("langSelectsForms(%q) = %v, want %v", tag, got, want)
		}
	}
	c := &layoutCtx{fonts: newFontSet(loadTestFonts(t))}
	a, b := NewStyle(), NewStyle()
	a.Lang, b.Lang = "en", "tr"
	if c.shapingStyle(a, b) {
		t.Error("English and Turkish text share one shaped run")
	}
}

// A sharp s set in small capitals is two letters, and letter-spacing follows
// each of them, so the word is as wide as its spelling with two s.
func TestSmallCapsSharpSLetterSpacing(t *testing.T) {
	p := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:25px Ahem;letter-spacing:0.5em;font-variant:small-caps"><span id=a>Straße</span><br><span id=b>Strasse</span>`, 600, 200)
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if !near(a.W, b.W) {
		t.Fatalf("width of the sharp s spelling is %v, of ss %v", a.W, b.W)
	}
}

// A zero width non-joiner belongs to the cluster before it, so letter-spacing
// is not added a second time after it.
func TestLetterSpacingSkipsJoiners(t *testing.T) {
	p := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:20px Ahem;letter-spacing:5px"><span id=a>fi</span><br><span id=b>f`+"\u200c"+`i</span>`, 600, 200)
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if !near(a.W, b.W) {
		t.Fatalf("with a joiner the width is %v, without %v", b.W, a.W)
	}
}

// Letter-spacing outranks the @font-face descriptor and font-variant-ligatures
// for ligatures, and font-feature-settings outranks it.
func TestLetterSpacingLigaturePrecedence(t *testing.T) {
	find := func(fs []FontFeature, tag string) (uint32, bool) {
		v, ok := uint32(0), false
		for _, f := range fs {
			if f.Tag == tag {
				v, ok = f.Value, true
			}
		}
		return v, ok
	}
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if v, ok := find(fontFeatureList(get(map[string]string{"letter-spacing": "0.1em", "font-variant-ligatures": "common-ligatures"})), "liga"); !ok || v != 0 {
		t.Errorf("letter-spacing over font-variant-ligatures: liga = %v, %v", v, ok)
	}
	if v, ok := find(fontFeatureList(get(map[string]string{"letter-spacing": "0.1em", "font-feature-settings": "'liga' on"})), "liga"); !ok || v != 1 {
		t.Errorf("font-feature-settings over letter-spacing: liga = %v, %v", v, ok)
	}
	if _, ok := find(fontFeatureList(get(map[string]string{"letter-spacing": "0px"})), "liga"); ok {
		t.Error("zero letter-spacing set liga")
	}
	st := NewStyle()
	st.LetterSpacing = 2
	ff := &FontFace{features: []FontFeature{{"liga", 1}}}
	fs := newFontSet(loadTestFonts(t))
	got := fontFeaturesIn(st, ff, fs)
	for _, f := range got {
		if f.Tag == onefontTag("liga") && f.Value != 0 {
			t.Error("@font-face liga on beat letter-spacing")
		}
	}
}

func onefontTag(s string) onefont.Tag { return onefont.MakeTag(s) }
