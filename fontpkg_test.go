package onerender

import (
	"strings"
	"testing"
)

func TestFontPackageRegistry(t *testing.T) {
	sans := readTestFont(t, "LiberationSans-Regular.ttf")
	mono := readTestFont(t, "LiberationMono-Regular.ttf")
	RegisterFontPackage(FontPackage{Name: "zz-test-b", Kind: PackageOptional, Files: []FontPackageFile{{Name: "m.ttf", Data: mono}}})
	RegisterFontPackage(FontPackage{Name: "zz-test-a", Kind: PackageDefault, Files: []FontPackageFile{{Name: "s.ttf", Data: sans}}})
	RegisterFontPackage(FontPackage{Name: "zz-test-b", Kind: PackageOptional, Files: []FontPackageFile{{Name: "m.ttf", Data: mono}}})
	var names []string
	for _, p := range RegisteredFontPackages() {
		if len(p.Name) > 8 && p.Name[:8] == "zz-test-" {
			names = append(names, p.Name)
		}
	}
	if len(names) != 2 || names[0] != "zz-test-a" || names[1] != "zz-test-b" {
		t.Fatalf("order %v: defaults come first and a name registers once", names)
	}
	f := NewRegisteredFonts()
	if f.Len() != 2 {
		t.Fatalf("faces = %d", f.Len())
	}
	// A file shipped by two packages is added once.
	n, err := f.AddPackage(FontPackage{Name: "again", Files: []FontPackageFile{{Name: "s.ttf", Data: sans}}})
	if n != 0 || err != nil {
		t.Errorf("duplicate file: %d %v", n, err)
	}
	// A fallback-only face is chosen by its exact family name, never by an
	// alias.
	g := &Fonts{}
	if _, err := g.AddPackage(FontPackage{Name: "fb", Kind: PackageFallback, Files: []FontPackageFile{{Name: "m.ttf", Data: mono}}}); err != nil {
		t.Fatal(err)
	}
	if len(g.hostFaces("liberation mono")) != 1 {
		t.Error("fallback face does not answer to its exact family name")
	}
	if len(g.hostFaces("monospace")) != 0 || len(g.hostFaces("courier new")) != 0 {
		t.Error("fallback face answers to a generic keyword or alias")
	}
}

func TestAnalyzeBidiAndLineBreaks(t *testing.T) {
	r := AnalyzeBidi([]rune("ab \u05d0\u05d1 cd"), BaseDirectionAuto)
	want := []int{0, 1, 2, 4, 3, 5, 6, 7}
	if r.ParagraphLevel != 0 || len(r.Order) != len(want) {
		t.Fatalf("%+v", r)
	}
	for i := range want {
		if r.Order[i] != want[i] {
			t.Fatalf("order %v, want %v", r.Order, want)
		}
	}
	if r.Levels[3] != 1 || r.Levels[0] != 0 {
		t.Errorf("levels %v", r.Levels)
	}
	if got := AnalyzeBidi([]rune("\u202aa"), BaseDirectionAuto).Levels; got[0] != -1 {
		t.Errorf("an embedding control is removed by rule X9: %v", got)
	}
	br := LineBreakOpportunities([]rune("aa bb\ncc"))
	if len(br) != 3 || br[0] != 3 || br[1] != 6 || br[2] != 8 {
		t.Errorf("breaks %v", br)
	}
}

func TestNewFontsIgnoresTheRegistry(t *testing.T) {
	if f := NewFonts(); f.Len() != 0 {
		t.Errorf("NewFonts() holds %d faces", f.Len())
	}
	p := NewPage(Options{Fonts: NewFonts()})
	if n := p.DiagnosticReport().Count(DiagMissingGlyph); n != 0 {
		t.Errorf("an explicit empty set notes %d missing-glyph diagnostics, want none", n)
	}
}

func TestNilFontsMeansTheRegisteredPackages(t *testing.T) {
	p := NewPage(Options{})
	ds := p.Diagnostics()
	if NewRegisteredFonts().Len() == 0 {
		// Nothing is imported in this test binary: the page says why text takes no room.
		if len(ds) != 1 || ds[0].Kind != DiagMissingGlyph || !strings.Contains(ds[0].Message, "defaultfonts") {
			t.Errorf("diagnostics %v, want one missing-glyph note naming defaultfonts", ds)
		}
	} else if len(ds) != 0 {
		t.Errorf("diagnostics %v with fonts registered", ds)
	}
	if q := NewPage(Options{Fonts: &Fonts{}}); len(q.Diagnostics()) != 0 {
		t.Errorf("&Fonts{} means none on purpose, yet %v", q.Diagnostics())
	}
}
