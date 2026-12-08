package onerender

import (
	"slices"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onehtml/css"
)

func featureSet(t *testing.T, sheet string) *fontSet {
	t.Helper()
	sh, err := onehtml.ParseStylesheet([]byte(sheet))
	if err != nil {
		t.Fatal(err)
	}
	fs := &fontSet{}
	lo := layerOrder{}
	for r := range sh.Rules() {
		if sel := r.Selector(); len(sel) > 6 && sel[:6] == "@layer" {
			for _, n := range layerNames(sel) {
				lo.note(n)
			}
		}
		fs.addFeatureValues(r, css.Environment{}, lo)
	}
	return fs
}

// font-variant-alternates names resolve through @font-feature-values to
// OpenType features; unknown names are ignored, later rules override earlier
// ones of the same name, and a later cascade layer overrides an earlier one
// whatever the source order (CSS Fonts 4 sections 6.8 and 6.8.1).
func TestAlternateFeatures(t *testing.T) {
	fs := featureSet(t, `
@layer one, two, three;
@layer three { @font-feature-values F { @styleset { foo: 1; bar: 1 } } }
@layer one { @font-feature-values F { @styleset { foo: 2; bar: 2; baz: 2 } } }
@layer two { @font-feature-values F { @styleset { baz: 3 } } }
@font-feature-values F { @stylistic { s: 2 } @swash { w: 4 } @character-variant { c: 3 5; d: 7 } @ornaments { o: 1 } @annotation { a: 2 } }
@font-feature-values F { @stylistic { s: 3 } }`)
	for _, c := range []struct {
		in   string
		want []FontFeature
	}{
		{"historical-forms", []FontFeature{{"hist", 1}}},
		{"stylistic(s)", []FontFeature{{"salt", 3}}},
		{"stylistic(nope)", nil},
		{"swash(w) ornaments(o) annotation(a)", []FontFeature{{"swsh", 4}, {"cswh", 4}, {"ornm", 1}, {"nalt", 2}}},
		{"character-variant(c, d)", []FontFeature{{"cv03", 5}, {"cv07", 1}}},
		{"styleset(foo, bar, baz)", []FontFeature{{"ss01", 1}, {"ss01", 1}, {"ss03", 1}}},
	} {
		got := fs.alternateFeatures(c.in, "f")
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: got %v want %v", c.in, got, c.want)
		}
	}
}
