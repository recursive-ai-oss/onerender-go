package onerender

import "testing"

func TestTextBoxMetricKeywords(t *testing.T) {
	want := map[TextBoxMetric]string{
		TextBoxMetricText: "text", TextBoxMetricCap: "cap", TextBoxMetricEx: "ex",
		TextBoxMetricAlphabetic: "alphabetic", TextBoxMetricLeading: "leading",
	}
	for m, s := range want {
		if m.String() != s {
			t.Errorf("%d is %q, want %q", uint8(m), m.String(), s)
		}
	}
	if e := parseTextBoxEdge("cap"); e.Over != TextBoxMetricCap || e.Under != TextBoxMetricAlphabetic {
		t.Errorf("edge %+v", e)
	}
}

func TestSkipInkValues(t *testing.T) {
	for in, want := range map[string]SkipInk{"": SkipInkAuto, "auto": SkipInkAuto, "none": SkipInkNone, " ALL ": SkipInkAll, "bogus": SkipInkAuto} {
		if got := parseSkipInk(in); got != want {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
	var d DecorationSpec
	if d.SkipInk != SkipInkAuto || SkipInkNone.String() != "none" || SkipInkAll.String() != "all" {
		t.Error("the zero value is not auto")
	}
}

func TestBorderShapeModes(t *testing.T) {
	one := parseBorderShape("circle(40%)")
	if one == nil || !one.Stroke || one.OuterBox != areaHalfBorder || one.InnerBox != 0 {
		t.Fatalf("one shape: %+v", one)
	}
	two := parseBorderShape("circle(50%) circle(30%)")
	if two == nil || two.Stroke || two.OuterBox != AreaBorder || two.InnerBox != AreaPadding || two.Inner.Kind != ClipShapeCircle {
		t.Fatalf("two shapes: %+v", two)
	}
	if parseBorderShape("circle() circle() circle()") != nil || parseBorderShape("none") != nil {
		t.Error("three shapes or none must give no spec")
	}
}
