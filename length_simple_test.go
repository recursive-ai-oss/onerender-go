package onerender

import "testing"

// The fast path must agree with the general parser on every simple form.
func TestParseSimpleLengthMatchesCalcParser(t *testing.T) {
	for _, s := range []string{"0px", "-0px", "12px", "12.5px", "+3px", ".5px", "5.px", "1e3px", "0%", "-0%", "40%", "33.3%", "-10%", "+7%", "1.2.3px", "px", "%", "12", "12pt", "--3px", "1e", "12 px"} {
		got, gok := ParseLength(s)
		p := calcParser{s: s}
		var want Length
		n, ok := p.parseTop()
		if ok {
			want = lengthFromNode(n)
		}
		if gok != ok || (ok && !lengthSame(got, want)) {
			t.Errorf("ParseLength(%q) = %+v, %v; general parser %+v, %v", s, got, gok, want, ok)
		}
	}
	if n := testing.AllocsPerRun(100, func() { ParseLength("12.5px"); ParseLength("40%") }); n != 0 {
		t.Errorf("simple lengths allocate %v times", n)
	}
}

func lengthSame(a, b Length) bool {
	return a.Kind == b.Kind && a.Px == b.Px && a.Pct == b.Pct && a.expr == nil && b.expr == nil
}
