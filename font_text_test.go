package onerender

import "testing"

func TestParseSizeAdjust(t *testing.T) {
	for _, c := range []struct {
		in   string
		want FontSizeAdjust
	}{
		{"none", FontSizeAdjust{}},
		{"0.5", FontSizeAdjust{Metric: FontSizeAdjustEx, Value: 0.5}},
		{"cap-height 0.7", FontSizeAdjust{Metric: FontSizeAdjustCap, Value: 0.7}},
		{"ch-width from-font", FontSizeAdjust{Metric: FontSizeAdjustCh, FromFont: true}},
		{"-1", FontSizeAdjust{}},
		{"bogus 1", FontSizeAdjust{}},
		{"inf", FontSizeAdjust{}},
		{"infinity", FontSizeAdjust{}},
		{"nan", FontSizeAdjust{}},
		{"0x1p-2", FontSizeAdjust{}},
		{"1_0", FontSizeAdjust{}},
		{"5e-1", FontSizeAdjust{Metric: FontSizeAdjustEx, Value: 0.5}},
	} {
		if got := parseSizeAdjust(c.in); got != c.want {
			t.Errorf("%q: got %+v want %+v", c.in, got, c.want)
		}
	}
}

func TestFontShorthandSize(t *testing.T) {
	for in, want := range map[string]string{
		"medium Carlito":                             "medium",
		"italic bold 30px/2 Caladea":                 "30px",
		"oblique 10deg 700 condensed 24px/1.5 serif": "24px",
		"larger serif":                               "larger",
		"bold":                                       "",
	} {
		got, _ := fontShorthandSize(in)
		if got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestMonospaceKeywordSize(t *testing.T) {
	if monospaceKeywordSize(3) != 12 || monospaceKeywordSize(4) != 13 || monospaceKeywordSize(5) != 16 {
		t.Fatal("small, medium and large of monospace should be 12, 13 and 16")
	}
}

func TestTailorFor(t *testing.T) {
	s := "ぁー"
	if tailorFor(s, breakKey{mode: LineBreakStrict}) != s {
		t.Error("strict keeps CJ")
	}
	if tailorFor(s, breakKey{mode: LineBreakNormal}) == s {
		t.Error("normal turns CJ into ID")
	}
	if tailorFor("日本", breakKey{keepAll: true}) == "日本" {
		t.Error("keep-all turns ideographs alphabetic")
	}
	if len(tailorFor("日本ー", breakKey{keepAll: true})) != len("日本ー") {
		t.Error("stand-ins keep the byte length")
	}
}

func TestTrimHalf(t *testing.T) {
	ps := []byte("。「括」、！")
	if trimHalf(ps, 0, TextSpacingTrimNormal) {
		t.Error("closing before opening stays full")
	}
	if !trimHalf(ps, 3, TextSpacingTrimNormal) {
		t.Error("opening after closing is half")
	}
	if !trimHalf(ps, 9, TextSpacingTrimNormal) {
		t.Error("closing before closing is half")
	}
	if trimHalf(ps, 3, TextSpacingTrimSpaceAll) {
		t.Error("space-all trims nothing")
	}
}

// The font-variant and font-synthesis shorthands reach the typed style through
// their longhands.
func TestFontVariantAndSynthesisShorthands(t *testing.T) {
	p, doc := loadTest(t, `<div id=a style="font-variant:small-caps oldstyle-nums;font-synthesis:small-caps">x</div>`)
	n := p.NodeOf(doc.ElementByID("a"))
	st := p.Tree().Style(n)
	if st.FontCaps != CapsSmall {
		t.Error("font-variant: small-caps did not reach font-variant-caps")
	}
	if !st.FontNoSynthWeight || !st.FontNoSynthStyle || st.FontNoSynthSmallCaps {
		t.Errorf("font-synthesis: small-caps gave no-synth weight %v style %v small-caps %v", st.FontNoSynthWeight, st.FontNoSynthStyle, st.FontNoSynthSmallCaps)
	}
}

func TestGSUBFeatureTags(t *testing.T) {
	tbl := []byte{0, 1, 0, 0, 0, 0, 0, 10, 0, 0, 0, 2, 's', 'm', 'c', 'p', 0, 0, 'c', '2', 's', 'c', 0, 0}
	got := gsubFeatureTags(tbl)
	if len(got) != 2 || got[0] != "smcp" || got[1] != "c2sc" {
		t.Errorf("got %v", got)
	}
}
