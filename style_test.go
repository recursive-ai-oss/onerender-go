package onerender

import "testing"

func TestParseLength(t *testing.T) {
	// CSS Values 4 section 5 and CSS Sizing 3 section 2: the values a computed
	// width or margin serializes to.
	cases := []struct {
		in   string
		want Length
		ok   bool
	}{
		{"auto", Length{}, true},
		{"  12px ", PxLength(12), true},
		{"-3.5px", PxLength(-3.5), true},
		{"0", PxLength(0), true},
		{"50%", PercentLength(50), true},
		{"none", Length{Kind: LengthNone}, true},
		{"min-content", Length{Kind: LengthMinContent}, true},
		{"max-content", Length{Kind: LengthMaxContent}, true},
		{"stretch", Length{Kind: LengthStretch}, true},
		{"", Length{}, false},
		{"px", Length{}, false},
		{"calc(", Length{}, false},
	}
	for _, c := range cases {
		got, ok := ParseLength(c.in)
		if ok != c.ok || (ok && (got.Kind != c.want.Kind || got.Px != c.want.Px || got.Pct != c.want.Pct)) {
			t.Errorf("ParseLength(%q) = %+v, %v; want %+v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestParseLengthCalc(t *testing.T) {
	l, ok := ParseLength("calc(50% - 10px)")
	if !ok || !l.HasPercent() || !near(l.Resolve(200), 90) {
		t.Errorf("calc(50%% - 10px) = %+v, %v; resolves to %v, want 90", l, ok, l.Resolve(200))
	}
	l, ok = ParseLength("min(30px, 50%)")
	if !ok || !near(l.Resolve(100), 30) || !near(l.Resolve(40), 20) {
		t.Errorf("min() = %+v, %v", l, ok)
	}
	if PxLength(7).Resolve(1000) != 7 || PercentLength(25).Resolve(80) != 20 {
		t.Error("Resolve of px or percent")
	}
	if (Length{Kind: LengthMaxContent}).Resolve(50) != 0 {
		t.Error("a keyword resolves to 0")
	}
}

func TestParseLengthHostile(t *testing.T) {
	// Deeply nested calc() must stop at a bound, not recurse on its input.
	deep := ""
	for i := 0; i < 5000; i++ {
		deep += "calc("
	}
	deep += "1px"
	for i := 0; i < 5000; i++ {
		deep += ")"
	}
	ParseLength(deep)
	ParseLength("calc(1px / 0)")
	ParseLength("calc(1e999px)")
}

func TestComputedValues(t *testing.T) {
	// The cascade's values reach the typed style: inheritance, units and
	// keywords resolve to px and enums.
	p := newTestPage(t, `<style>
body{margin:0;font-size:20px;color:#336699}
#a{width:10em;padding:1em 2em;margin:0 auto;float:left;position:relative;z-index:3}
#b{display:inline-block;opacity:.5;overflow:hidden;visibility:hidden}
</style><div id=a><span id=b>t</span></div>`, 400, 300)
	t1 := p.Tree()
	sa, sb := t1.Style(byID(t, p, "a")), t1.Style(byID(t, p, "b"))
	if sa.Float != FloatLeft || sa.Position != PositionRelative || sa.Display != DisplayBlock {
		t.Errorf("a: float=%v position=%v display=%v", sa.Float, sa.Position, sa.Display)
	}
	if sa.Width.Kind != LengthPx || !near(sa.Width.Px, 200) {
		t.Errorf("width 10em at 20px = %+v, want 200px", sa.Width)
	}
	if !near(sa.Padding[0].Px, 20) || !near(sa.Padding[1].Px, 40) {
		t.Errorf("padding = %+v", sa.Padding)
	}
	if !sa.ZIndexSet || sa.ZIndex != 3 {
		t.Errorf("z-index = %d (set %v)", sa.ZIndex, sa.ZIndexSet)
	}
	if sa.FontSize != 20 || sb.FontSize != 20 {
		t.Errorf("font-size is inherited: %v, %v", sa.FontSize, sb.FontSize)
	}
	// color is inherited; opacity, overflow and display are not.
	if sb.Color != sa.Color || sa.Color.A == 0 {
		t.Errorf("colour not inherited: %+v vs %+v", sb.Color, sa.Color)
	}
	if sb.Opacity != 0.5 || sb.OverflowX != OverflowHidden || sb.Display != DisplayInlineBlock {
		t.Errorf("b: opacity=%v overflow=%v display=%v", sb.Opacity, sb.OverflowX, sb.Display)
	}
	if sb.Visible != VisibilityHidden {
		t.Error("visibility not computed")
	}
}

func TestResolvedValue(t *testing.T) {
	// CSSOM section 6.7.2: getComputedStyle reports used px for width and height.
	p := newTestPage(t, `<style>body{margin:0}#a{width:50%;margin-left:auto;margin-right:auto;height:20px}</style><div id=a></div>`, 400, 300)
	a := byID(t, p, "a")
	for name, want := range map[string]string{"width": "200px", "height": "20px", "margin-left": "100px", "display": "block"} {
		if got, ok := p.ResolvedValue(a, "", name); !ok || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, ok, want)
		}
	}
	if _, ok := p.ResolvedValue(a, "", "no-such-property"); ok {
		t.Error("unknown property reported ok")
	}
	if _, ok := p.ResolvedValue(NoNode, "", "width"); ok {
		t.Error("NoNode reported ok")
	}
}

func TestStyleInheritAndEquality(t *testing.T) {
	parent := NewStyle()
	parent.FontSize = 33
	parent.Color = Color{R: 1, A: 1}
	parent.Width = PxLength(90)
	child := NewStyle()
	child.InheritFrom(parent)
	if child.FontSize != 33 || child.Color != parent.Color {
		t.Error("inherited properties not copied")
	}
	if !child.Width.IsAuto() {
		t.Error("width is not inherited")
	}
	a, b := NewStyle(), NewStyle()
	if !styleEqual(a, b) {
		t.Error("two initial styles differ")
	}
	b.Margin[2] = PxLength(1)
	if styleEqual(a, b) {
		t.Error("styles with different margins are equal")
	}
}
