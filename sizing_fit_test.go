package onerender

import "testing"

// fit-content(<length-percentage>) clamps the argument between the min-content
// and max-content sizes (CSS Sizing 3 section 5.1), on width, min-width and
// max-width alike.
func TestFitContentFunctionOnWidthAndLimits(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:400px">
<div id=w style="width:fit-content(120px)">Hello world</div>
<div id=small style="width:fit-content(50px)">Hello world</div>
<div id=pct style="width:fit-content(15%)">Hello world</div>
<div id=min style="width:10px;min-width:fit-content(1000px)">Hello world</div>
<div id=max style="width:300px;max-width:fit-content(1px)">Hello world</div>
</div></body>`, 800, 600)
	mn, mx := 37.328125, 76.875
	for _, c := range []struct {
		id string
		w  float64
	}{{"w", mx}, {"small", 50}, {"pct", 60}, {"min", mx}, {"max", mn}} {
		if r := rectOf(t, p, c.id); !near(r.W, c.w) {
			t.Errorf("#%s width = %v, want %v", c.id, r.W, c.w)
		}
	}
}

// A percentage in fit-content() is cyclic in an intrinsic contribution: it
// counts as unbounded, so the result is the content size (CSS Sizing 3
// section 5.2.1).
func TestFitContentPercentageIsCyclicInContributions(t *testing.T) {
	cell := `<div style="display:inline-block;width:50px"></div><div style="display:inline-block;width:50px"></div>`
	for _, c := range []struct{ outer, inner string }{
		{"width:min-content", "width:200px;max-width:fit-content(50%)"},
		{"width:max-content", "width:200px;max-width:fit-content(50%)"},
		{"width:max-content", "width:fit-content(50%)"},
	} {
		p := newTestPage(t, `<body style="margin:0"><div id=o style="`+c.outer+`;height:50px"><div style="font-size:0;`+c.inner+`">`+cell+`</div></div>`, 800, 600)
		if r := rectOf(t, p, "o"); !near(r.W, 100) {
			t.Errorf("%s > %s: width %v, want 100", c.outer, c.inner, r.W)
		}
	}
}
