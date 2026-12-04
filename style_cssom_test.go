package onerender

import (
	"math"
	"strings"
	"testing"
)

func TestResolvedValueCSSOMSerialization(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px 'Liberation Sans'">
<div id=a style="width:200px;height:100px;transform:translate(10px,20px) rotate(90deg);transform-origin:left top;
 background-image:url(img/a.png);background-color:#ff000080;
 box-shadow:2px 3px 4px red;filter:blur(2px) drop-shadow(1px 1px 2px blue);
 text-indent:calc(10px + 5px);column-rule-width:thin;counter-reset:x 2 y;
 --Mixed: Value ;"></div>
<div id=g style="display:grid;grid-template-columns:repeat(2,50px) 1fr;width:300px"><i>a</i><i>b</i><i>c</i></div>
<div id=r style="position:absolute;left:10px;top:7px;width:30px;height:20px"></div>
<div id=m style="rotate:45deg;scale:2;translate:5px"></div>`, 400, 300)
	cases := []struct{ id, prop, want string }{
		{"a", "transform", "matrix(0, 1, -1, 0, 10, 20)"},
		{"a", "transform-origin", "0px 0px"},
		{"a", "background-image", `url("img/a.png")`},
		{"a", "background-color", "rgba(255, 0, 0, 0.5)"},
		{"a", "box-shadow", "rgb(255, 0, 0) 2px 3px 4px 0px"},
		{"a", "text-indent", "15px"},
		{"a", "column-rule-width", "1px"}, // browsers report the declared width even with no rule style
		{"a", "counter-reset", "x 2 y 0"},
		{"a", "--Mixed", "Value"},
		{"g", "grid-template-columns", "50px 50px 200px"},
		{"r", "left", "10px"},
		{"r", "top", "7px"},
		{"m", "rotate", "45deg"},
		{"m", "scale", "2"},
		{"m", "translate", "5px"},
	}
	for _, c := range cases {
		got, ok := p.ResolvedValue(byID(t, p, c.id), "", c.prop)
		if !ok || got != c.want {
			t.Errorf("%s %s = %q (%v), want %q", c.id, c.prop, got, ok, c.want)
		}
	}
}

func TestEvalMath(t *testing.T) {
	c := unitCtx{fs: 16, rootFs: 16, vw: 10, vh: 8}
	cases := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"calc(1 + 2 * 3)", 7, true},
		{"calc(10px + 5px)", 15, true},
		{"calc(1turn / 4)", 90, true},
		{"min(3px, 1px, 2px)", 1, true},
		{"max(3px, 1px)", 3, true},
		{"clamp(1px, 5px, 3px)", 3, true},
		{"calc(2em)", 32, true},
		{"calc(", 0, false},
		{"calc(1px + 1s)", 0, false},
		{"", 0, false},
	}
	for _, c0 := range cases {
		v, ok := evalMath(c0.in, c)
		if ok != c0.ok || ok && math.Abs(v.v-c0.want) > 1e-9 {
			t.Errorf("evalMath(%q) = %v, %v; want %v, %v", c0.in, v.v, ok, c0.want, c0.ok)
		}
	}
}

func TestEvalMathDepthIsBounded(t *testing.T) {
	deep := strings.Repeat("calc(", 100000) + "1" + strings.Repeat(")", 100000)
	if _, ok := evalMath(deep, unitCtx{}); ok {
		t.Error("absurdly nested expression accepted")
	}
}

func TestTransformMatrix(t *testing.T) {
	c := unitCtx{fs: 16, rootFs: 16}
	m, ok := transformMatrix("scale(2) translate(5px, 0)", 100, 50, c)
	if !ok || m.text() != "matrix(2, 0, 0, 2, 10, 0)" {
		t.Errorf("got %q %v", m.text(), ok)
	}
	m, ok = transformMatrix("rotateX(90deg)", 100, 50, c)
	if !ok || !strings.HasPrefix(m.text(), "matrix3d(") {
		t.Errorf("3D transform printed %q %v", m.text(), ok)
	}
	for _, bad := range []string{"translate(", "foo(1)", "rotate(1px)", "matrix(1,2)"} {
		if _, ok := transformMatrix(bad, 1, 1, c); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestTrackListText(t *testing.T) {
	c := unitCtx{fs: 16, rootFs: 16}
	if got := trackListText("repeat(2, 1fr) minmax(10px, 2em)", c); got == "" {
		t.Error("empty serialization of a valid track list")
	}
	_ = trackListText("repeat(", c) // must not panic
}

func TestCSSQuoteAndIdent(t *testing.T) {
	if got := cssQuote(`a"b\c`); got != `"a\"b\\c"` {
		t.Errorf("cssQuote = %s", got)
	}
	if got := serializeIdent("1a b"); got != `\31 a\ b` {
		t.Errorf("serializeIdent = %s", got)
	}
}

func FuzzCSSOM(f *testing.F) {
	for _, s := range []string{
		"calc(1 + 2)", "min(1px, 2%)", "translate(10px, 20px) rotate(1turn)", "scale3d(1,2,3)",
		"matrix3d(1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1)", "circle(50% at 10px 10px)", "inset(1px round 2px)",
		"polygon(0 0, 1px 1px, 2px 0)", "path('M0 0L10 10')", "repeat(auto-fill, minmax(10px, 1fr))",
		"calc(", "))((", "calc(1px/0)", "rotate(1e999deg)", "1e400px",
		strings.Repeat("calc(", 200),
	} {
		f.Add(s)
	}
	c := unitCtx{fs: 16, rootFs: 16, vw: 12.8, vh: 8}
	f.Fuzz(func(t *testing.T, s string) {
		a, aok := evalMath(s, c)
		b, bok := evalMath(s, c)
		if aok != bok || aok && a != b && !(math.IsNaN(a.v) && math.IsNaN(b.v)) {
			t.Fatalf("evalMath(%q) not deterministic", s)
		}
		if m, ok := transformMatrix(s, 100, 50, c); ok {
			_ = m.text()
		}
		_ = clipPathText(s, c)
		_ = trackListText(s, c)
		_ = angleTextOK(s, c)
		_ = counterText("counter-reset", s)
		_ = featureSettingsText(s)
		_ = identListText(s)
		_ = filterText(s, c, "red")
		_ = shadowListText(s, true, c, "red")
	})
}

func angleTextOK(s string, c unitCtx) bool {
	_, ok := angleText(s, c)
	return ok
}
