package onerender

import (
	"os"
	"path/filepath"
	"testing"
)

// The initial font-family is the language's standard font: for Japanese that
// is the regional ideographic face, which then also sets the Latin text. The
// keyword serif is only the generic serif face, so it keeps its own font.
func TestInitialFontFamilyIsLanguageStandardFont(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "fonts", "LiberationSans-Regular.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	f := &Fonts{}
	if err := f.AddFace(b, FaceOptions{Family: "Liberation Serif"}); err != nil {
		t.Fatal(err)
	}
	if err := f.AddFace(b, FaceOptions{Family: "Noto Sans CJK JP"}); err != nil {
		t.Fatal(err)
	}
	primary := func(initial bool, lang string) string {
		st := NewStyle()
		st.FontFamily = []string{"serif"}
		st.FontFamilyInitial = initial
		st.Lang = lang
		c := newFontSet(f).resolve(st)
		if c.primary == nil {
			return ""
		}
		return c.primary.Family
	}
	if got := primary(true, "ja"); got != "noto sans cjk jp" {
		t.Errorf("initial family with lang=ja: primary %q, want the Japanese face", got)
	}
	if got := primary(false, "ja"); got != "liberation serif" {
		t.Errorf("serif keyword with lang=ja: primary %q, want Liberation Serif", got)
	}
	if got := primary(true, "en"); got != "liberation serif" {
		t.Errorf("initial family with lang=en: primary %q, want Liberation Serif", got)
	}
}

// Only a font-family that no declaration set is the initial one, and the
// property inherits that state.
func TestFontFamilyInitialFollowsCascade(t *testing.T) {
	p, _ := paintPage(t, `<body lang="ja"><p id=a>x</p><p id=b style="font-family:serif">x</p><div style="font-family:serif"><p id=c>x</p></div>`)
	st := func(id string) *Style { return p.Tree().Style(byIDNoFail(p, id)) }
	if !st("a").FontFamilyInitial {
		t.Error("untouched paragraph: want the initial family")
	}
	if st("b").FontFamilyInitial || st("c").FontFamilyInitial {
		t.Error("a declared family, or one inherited from it, is not the initial family")
	}
}
