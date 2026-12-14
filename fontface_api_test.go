package onerender

import "testing"

func TestDocumentFonts(t *testing.T) {
	fonts := &Fonts{}
	if _, err := fonts.Add(readTestFont(t, "LiberationSans-Regular.ttf")); err != nil {
		t.Fatal(err)
	}
	mono := readTestFont(t, "LiberationMono-Regular.ttf")
	html := `<style>@font-face{font-family:"Kit A";src:url(m.ttf);unicode-range:U+0041-005A}
@font-face{font-family:"Kit A";src:url(m.ttf);font-weight:700;font-display:swap}
@font-face{font-family:Gone;src:url(none.ttf);font-stretch:condensed;font-feature-settings:"liga" 0}</style>
<p style="font:20px 'Kit A'">ABC xyz</p>`
	p := pageWith(t, fonts, func(u string) ([]byte, bool) { return mono, u == "m.ttf" }, html)

	faces := p.DocumentFonts()
	want := []struct{ id, status, display string }{
		{"Kit A#normal#normal#U+41-5A", "loaded", "auto"},
		{"Kit A#700#normal#U+0-10FFFF", "unloaded", "swap"},
		{"Gone#normal#normal#U+0-10FFFF", "unloaded", "auto"},
	}
	if len(faces) != len(want) {
		t.Fatalf("%d faces, want %d", len(faces), len(want))
	}
	for i, w := range want {
		if faces[i].ID() != w.id || faces[i].Status.String() != w.status || faces[i].Display != w.display {
			t.Errorf("face %d: %s %s %s, want %v", i, faces[i].ID(), faces[i].Status, faces[i].Display, w)
		}
	}
	if faces[2].Stretch != "condensed" || faces[2].FeatureSettings != `"liga" 0` {
		t.Errorf("descriptors: %+v", faces[2])
	}

	// Characters outside every range of the best-matching faces need nothing.
	if !p.CheckDocumentFonts("Kit A", "a") || !p.CheckDocumentFonts("Nope", "x") || !p.CheckDocumentFonts("Kit A", "A") {
		t.Error("check of loaded or unneeded faces")
	}
	if p.CheckDocumentFonts("Gone", "x") {
		t.Error("check of an unloaded face")
	}
	if got := p.LoadDocumentFonts("Kit A", "b"); len(got) != 0 {
		t.Errorf("loaded %v for a character no best-matching face covers", got)
	}
	if got := p.LoadDocumentFonts("Gone", "x"); len(got) != 1 || got[0].Status != FontFaceError {
		t.Errorf("a face with no source: %v", got)
	}

	ch := p.DocumentFontChanges()
	if len(ch) != 3 || ch[0].Kind != FontFaceAdded {
		t.Fatalf("first changes %v", ch)
	}
	if ch = p.DocumentFontChanges(); len(ch) != 0 {
		t.Fatalf("changes without a change: %v", ch)
	}
}
