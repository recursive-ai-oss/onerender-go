package onerender

import "testing"

func TestGapListAssignment(t *testing.T) {
	c := &gapCtx{dpr: 1}
	l, ok := parseGapList("1px, repeat(auto, 2px, 3px), 4px", c.lineWidth)
	if !ok {
		t.Fatal("list rejected")
	}
	want := []float64{1, 2, 3, 2, 4}
	for i, w := range want {
		if got := l.at(i, len(want), 0); got != w {
			t.Errorf("gap %d: got %v, want %v", i, got, w)
		}
	}
	if _, ok := parseGapList("repeat(auto, 1px), repeat(auto, 2px)", c.lineWidth); ok {
		t.Error("two auto repeaters accepted")
	}
	cyc, _ := parseGapList("1px, 2px", c.lineWidth)
	if cyc.at(2, 3, 0) != 1 {
		t.Error("a list without auto repeater should cycle")
	}
}

func TestGapShorthandAndInset(t *testing.T) {
	c := &gapCtx{dpr: 1, cur: Color{0, 0, 0, 1}}
	g := newGapStyle(c.cur)
	g.apply(c, "row-rule", "4px solid red")
	g.apply(c, "column-rule-inset", "1px / 2px 3px")
	g.apply(c, "rule-break", "intersection")
	r := &g.axis[gapRow]
	if r.widthAt(0, 1) != 4 || r.styleAt(0, 1) != BorderSolid {
		t.Errorf("row-rule not applied: %v %v", r.widthAt(0, 1), r.styleAt(0, 1))
	}
	col := &g.axis[gapCol]
	if col.inset[insetCapStart].l.Px != 1 || col.inset[insetCapEnd].l.Px != 1 || col.inset[insetJunctionStart].l.Px != 2 || col.inset[insetJunctionEnd].l.Px != 3 {
		t.Errorf("inset shorthand: %+v", col.inset)
	}
	if col.brk != gapBreakIntersection || r.brk != gapBreakIntersection {
		t.Error("rule-break should set both axes")
	}
	g.apply(c, "row-rule-width", "-1px")
	if r.widthAt(0, 1) != 4 {
		t.Error("a negative width must be ignored")
	}
}
