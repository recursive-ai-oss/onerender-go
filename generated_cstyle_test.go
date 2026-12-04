package onerender

import (
	"testing"
)

func TestCounterStyleRuleSystems(t *testing.T) {
	// CSS Counter Styles 3 section 3.1: each system's algorithm, padding and
	// negative sign, and the fallback for values outside a style's range.
	p := newTestPage(t, `<style>
@counter-style cyc { system: cyclic; symbols: "a" "b" "c"; }
@counter-style sym { system: symbolic; symbols: "*" "†"; }
@counter-style alp { system: alphabetic; symbols: x y; }
@counter-style num { system: numeric; symbols: "0" "1"; negative: "(" ")"; pad: 4 "_"; }
@counter-style fix { system: fixed 3; symbols: A B; fallback: upper-roman; }
@counter-style add { system: additive; additive-symbols: 5 V, 1 I; range: 1 infinite; }
@counter-style ext { system: extends decimal; prefix: "<"; suffix: ">"; }
@counter-style EXT2 { system: extends ext; suffix: "]"; }
.a { counter-set: v 3 } .b { counter-set: v 0 } .c { counter-set: v -3 }
b::before { content: counter(v, cyc) "|" counter(v, sym) "|" counter(v, alp) "|" counter(v, num) "|" counter(v, fix) "|" counter(v, add) "|" counter(v, ext) "|" counter(v, EXT2) ";"; }
</style><b class=a></b><b class=b></b><b class=c></b>`, 800, 300)
	got := pageText(p)
	want := "c|**|xx|__11|A|III|3|3;" + "c|0|0|___0|0|0|0|0;" + "c|-3|-3|(11)|-3|-3|-3|-3;"
	if got != want {
		t.Errorf("text = %q\n want %q", got, want)
	}
}

func TestCounterStyleListMarker(t *testing.T) {
	// A marker is the style's prefix, the counter and its suffix (CSS
	// Counter Styles 3 sections 3.5 and 3.6); extending circle keeps its
	// bullet and its one-space suffix.
	p := newTestPage(t, `<style>
@counter-style dots { system: extends circle; }
@counter-style paren { system: extends decimal; prefix: "("; suffix: ") "; }
ol { margin: 0; padding: 0; list-style-position: inside; }
</style><ol style="list-style-type: dots"><li>a</li></ol><ol style="list-style-type: paren"><li>b</li></ol>`, 400, 300)
	got := pageText(p)
	if want := "\u25E6 a(1) b"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestCounterStyleInvalid(t *testing.T) {
	// Names the spec forbids, and rules lacking the symbols their system
	// needs, define nothing: the style name is then unknown and counter()
	// writes decimal.
	p := newTestPage(t, `<style>
@counter-style decimal { system: cyclic; symbols: "x"; }
@counter-style bad { system: numeric; symbols: "0"; }
@counter-style ok { system: cyclic; symbols: "k"; }
@counter-style ok { system: cyclic; symbols: "z"; }
b::before { counter-increment: n; content: counter(n) counter(n, bad) counter(n, ok); }
</style><b></b>`, 400, 100)
	if got, want := pageText(p), "11z"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestCounterStyleHuge(t *testing.T) {
	// A symbolic style would write a billion symbols for a huge value; the
	// representation limit sends it to the fallback.
	p := newTestPage(t, `<style>
@counter-style s { system: symbolic; symbols: "*"; }
b::before { counter-set: n 1000000000; content: counter(n, s); }
</style><b></b>`, 400, 100)
	if got, want := pageText(p), "1000000000"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}
