package onerender

import "testing"

func trimHeight(t *testing.T, css, inner string) float64 {
	t.Helper()
	p := regressPage(t, `<div id=t style="font:20px/60px 'Liberation Sans';`+css+`">`+inner+`</div>`, 400, 400)
	return rectOf(t, p, "t").H
}

// text-box-trim cuts a block container's first and last lines down to the
// font's ascent and descent, whatever the line height (CSS Inline 3 section 6).
func TestTextBoxTrim(t *testing.T) {
	none := trimHeight(t, "", "x")
	both := trimHeight(t, "text-box-trim:trim-both", "x")
	start := trimHeight(t, "text-box-trim:trim-start", "x")
	end := trimHeight(t, "text-box-trim:trim-end", "x")
	if none != 60 || both >= 30 || both < 15 {
		t.Fatalf("none %v both %v", none, both)
	}
	if d := (none - start) + (none - end); !near(d, none-both) {
		t.Errorf("start %v and end %v trim %v together, want %v", start, end, d, none-both)
	}
	if h := trimHeight(t, "text-box-trim:trim-both;line-height:100px", "x"); !near(h, both) {
		t.Errorf("height %v with a taller line, want %v", h, both)
	}
	// Only the first and last lines are trimmed, and the shorthand works.
	two := trimHeight(t, "text-box:trim-both text", "x<br>x")
	if !near(two, both+60) {
		t.Errorf("two lines %v, want %v", two, both+60)
	}
	// A cap-to-alphabetic edge trims more than text does.
	if h := trimHeight(t, "text-box:trim-both cap alphabetic", "x"); h >= both {
		t.Errorf("cap edge %v, want less than %v", h, both)
	}
}

// The trim reaches a line through the first and last child blocks unless a
// border or padding lies between.
func TestTextBoxTrimPropagates(t *testing.T) {
	p := regressPage(t, `<div id=a style="font:20px/60px 'Liberation Sans';text-box-trim:trim-both"><div id=i>x</div></div>
<div id=b style="font:20px/60px 'Liberation Sans';text-box-trim:trim-both"><div id=j style="padding:1px">x</div></div>`, 400, 400)
	if a, b := rectOf(t, p, "a").H, rectOf(t, p, "b").H; a >= 30 || !near(b, 62) {
		t.Errorf("heights %v and %v, want a trimmed and b untrimmed with padding", a, b)
	}
}
