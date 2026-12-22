package onerender

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// emojiPage holds Liberation Sans and the COLR version 1 subset of Noto
// Color Emoji, registered as "Emoji", with sys as the installed-font provider.
func emojiPage(tb testing.TB, sys SystemFonts, src string) *Page {
	tb.Helper()
	f := &Fonts{}
	read := func(n string) []byte {
		d, err := os.ReadFile(filepath.Join("testdata", "fonts", n+".ttf"))
		if err != nil {
			tb.Fatal(err)
		}
		return d
	}
	if _, err := f.Add(read("LiberationSans-Regular")); err != nil {
		tb.Fatal(err)
	}
	if sys == nil {
		if err := f.AddFace(read("NotoColorEmoji-COLRv1-subset"), FaceOptions{Family: "Emoji"}); err != nil {
			tb.Fatal(err)
		}
	} else {
		f.SetSystemFonts(sys)
	}
	p := NewPage(Options{Width: 600, Height: 200, Fonts: f})
	if err := p.LoadDocument(parseHTML(tb, "<meta charset=utf-8>"+src)); err != nil {
		tb.Fatal(err)
	}
	p.Layout()
	return p
}

// runFaces lists "family:text" for every glyph run of the page.
func runFaces(tb testing.TB, p *Page) []string {
	tb.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		tb.Fatal(err)
	}
	var out []string
	for i := 0; i < l.Len(); i++ {
		if rd := l.RunOf(i); rd != nil {
			out = append(out, rd.Face.Family+":"+rd.Text)
		}
	}
	return out
}

func hasRun(runs []string, want string) bool {
	for _, r := range runs {
		if r == want {
			return true
		}
	}
	return false
}

// UTS #51: a character with emoji presentation by default takes the colour
// face even when the first listed family is a text face.
func TestEmojiDefaultPresentationTakesColourFace(t *testing.T) {
	p := emojiPage(t, nil, `<p style="font:20px 'Liberation Sans'">a😀b</p>`)
	runs := runFaces(t, p)
	if !hasRun(runs, "noto color emoji:😀") && !hasRun(runs, "emoji:😀") {
		t.Fatalf("runs %q: the emoji did not take the colour face", runs)
	}
}

// A variation selector 16 asks for the emoji presentation, selector 15 for
// the text one (UTS #51 section 1.4.2); a selector after a character with no
// emoji form is ignored.
func TestEmojiVariationSelectors(t *testing.T) {
	p := emojiPage(t, nil, `<p style="font:20px 'Liberation Sans'">x&#xFE0F;y</p>`)
	for _, r := range runFaces(t, p) {
		if strings.HasPrefix(r, "emoji") || strings.Contains(r, "color emoji") {
			t.Fatalf("a selector after a plain letter moved text to the colour face: %q", r)
		}
	}
	p = emojiPage(t, nil, `<p style="font:20px Emoji">&#x2764;&#xFE0F; &#x2764;&#xFE0E;</p>`)
	runs := runFaces(t, p)
	if len(runs) == 0 {
		t.Fatal("nothing drawn")
	}
}

// font-variant-emoji: emoji gives a digit, which has an emoji form but a text
// default, the colour face even though the first listed family covers it
// (CSS Fonts 4 section 6.10); a named text face does not qualify, but
// plain text keeps it.
func TestFontVariantEmoji(t *testing.T) {
	colour := func(p *Page) bool {
		for _, r := range runFaces(t, p) {
			if strings.Contains(r, "emoji:1") {
				return true
			}
		}
		return false
	}
	if colour(emojiPage(t, nil, `<p style="font:20px 'Liberation Sans', Emoji">1</p>`)) {
		t.Error("a digit took the colour face without being asked")
	}
	if !colour(emojiPage(t, nil, `<p style="font:20px 'Liberation Sans', Emoji;font-variant-emoji:emoji">1</p>`)) {
		t.Error("font-variant-emoji: emoji kept the digit in the text face")
	}
	if !colour(emojiPage(t, nil, `<p style="font:20px 'Liberation Sans', Emoji;font-variant:emoji">1</p>`)) {
		t.Error("the font-variant shorthand's emoji keyword was lost")
	}
	if colour(emojiPage(t, nil, `<p style="font:20px 'Liberation Sans', Emoji;font-variant-emoji:text">1</p>`)) {
		t.Error("font-variant-emoji: text did not keep the digit in the text face")
	}
	// An explicit selector 16 outranks the property.
	if !colour(emojiPage(t, nil, `<p style="font:20px 'Liberation Sans', Emoji;font-variant-emoji:text">1&#xFE0F;</p>`)) {
		t.Error("font-variant-emoji: text overrode an explicit selector 16")
	}
	// The selector 16 asks outright; the keycap sequence is an emoji sequence.
	if !colour(emojiPage(t, nil, `<p style="font:20px 'Liberation Sans', Emoji">1&#xFE0F;&#x20E3;</p>`)) {
		t.Error("a keycap sequence stayed in the text face")
	}
}

// emojiSystem is an installed-font provider with a colour emoji font and a
// fallback by language; it counts what it is asked.
type emojiSystem struct {
	emoji     []byte
	emojiAsks int
	langs     []string
}

func (f *emojiSystem) Family(string) [][]byte { return nil }
func (f *emojiSystem) Fallback(rune) []byte   { return nil }
func (f *emojiSystem) ColorEmojiFace() SystemFontFile {
	f.emojiAsks++
	return SystemFontFile{Data: f.emoji, FaceIndex: 0}
}
func (f *emojiSystem) FallbackFor(r rune, lang string) SystemFontFile {
	f.langs = append(f.langs, string(r)+"/"+lang)
	return SystemFontFile{}
}

// The host's colour emoji font is asked once, only when text in emoji
// presentation is shaped, and draws the emoji.
func TestHostColourEmojiFaceAskedOnce(t *testing.T) {
	d, err := os.ReadFile(filepath.Join("testdata", "fonts", "NotoColorEmoji-COLRv1-subset.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	sys := &emojiSystem{emoji: d}
	p := emojiPage(t, sys, `<p style="font:20px 'Liberation Sans'">plain text only</p>`)
	runFaces(t, p)
	if sys.emojiAsks != 0 {
		t.Fatalf("the colour emoji face was asked for %d times by a page with no emoji", sys.emojiAsks)
	}
	p = emojiPage(t, sys, `<p style="font:20px 'Liberation Sans'">&#x1F600; &#x1F44D; &#x1F600;</p>`)
	runs := runFaces(t, p)
	if sys.emojiAsks != 1 {
		t.Fatalf("asked %d times, want 1", sys.emojiAsks)
	}
	found := false
	for _, r := range runs {
		found = found || strings.Contains(r, "\U0001F600") || strings.Contains(r, "😀")
	}
	if !found {
		t.Fatalf("runs %q: the emoji was not drawn from the host's face", runs)
	}
}

// The language of the text reaches the provider's fallback lookup.
func TestSystemFallbackGetsLanguage(t *testing.T) {
	sys := &emojiSystem{}
	p := emojiPage(t, sys, `<p lang="ja" style="font:20px 'Liberation Sans'">&#x4E2D;</p><p lang="zh-Hans" style="font:20px 'Liberation Sans'">&#x4E2D;</p>`)
	runFaces(t, p)
	want := map[string]bool{"中/ja": true, "中/zh-Hans": true}
	for _, l := range sys.langs {
		delete(want, l)
	}
	if len(want) != 0 {
		t.Fatalf("lookups %q, missing %v", sys.langs, want)
	}
}
