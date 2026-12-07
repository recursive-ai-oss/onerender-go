package onerender

import "testing"

// calc-size() evaluates its expression with size standing for the basis
// (CSS Values 5 section 10.1).
func TestCalcSizeWidth(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:400px">
<div id=any style="width:calc-size(any, 50px)">x</div>
<div id=px style="width:calc-size(80px, size * 3)">x</div>
<div id=pct style="width:calc-size(any, 25%)">x</div>
<div id=max style="width:calc-size(max-content, size + 20px)">Hello world</div>
<div id=min style="width:calc-size(min-content, size * 2)">Hello world</div>
<div id=auto style="width:calc-size(auto, size - 100px)">x</div>
<div id=nest style="width:calc-size(calc-size(2in, 30px), size + 1px)">x</div>
</div></body>`, 800, 600)
	for _, c := range []struct {
		id string
		w  float64
	}{{"any", 50}, {"px", 240}, {"pct", 100}, {"max", 96.875}, {"min", 74.65625}, {"auto", 300}, {"nest", 31}} {
		if r := rectOf(t, p, c.id); !near(r.W, c.w) {
			t.Errorf("#%s width = %v, want %v", c.id, r.W, c.w)
		}
	}
}

func TestCalcSizeHeightAndLimits(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:400px">
<div id=h style="height:calc-size(auto, size + 30px)"><div style="height:20px"></div></div>
<div id=hp style="height:calc-size(10px, size * 2)"></div>
<div id=mn style="width:10px;min-width:calc-size(max-content, size / 2)">Hello world</div>
<div id=mx style="width:300px;max-width:calc-size(min-content, size + 5px)">Hello world</div>
</div></body>`, 800, 600)
	wantRect(t, p, "h", 0, 0, 400, 50)
	wantRect(t, p, "hp", 0, 50, 400, 20)
	if r := rectOf(t, p, "mn"); !near(r.W, 38.4375) {
		t.Errorf("min-width calc-size = %v", r.W)
	}
	if r := rectOf(t, p, "mx"); !near(r.W, 42.328125) {
		t.Errorf("max-width calc-size = %v", r.W)
	}
}
