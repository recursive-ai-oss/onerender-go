package onerender

import "testing"

// In a vertical writing mode a progress bar or meter runs along the vertical
// line: the inline size of its default look is its height (HTML Standard
// section 15.5.10 and 15.5.11, with CSS Writing Modes 4 section 6.2).
func TestVerticalProgressAndMeterSizes(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;writing-mode:vertical-rl;font:16px Liberation Sans"><progress id=p value=3 max=10></progress><meter id=m value=3 max=10></meter></body>`, 300, 300)
	if r := rectOf(t, p, "p"); !near(r.W, 16) || !near(r.H, 160) {
		t.Errorf("progress = %v, want 16 wide and 160 high", r)
	}
	if r := rectOf(t, p, "m"); !near(r.W, 16) || !near(r.H, 80) {
		t.Errorf("meter = %v, want 16 wide and 80 high", r)
	}
	h := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><progress id=p value=3 max=10></progress></body>`, 300, 300)
	if r := rectOf(t, h, "p"); !near(r.W, 160) || !near(r.H, 16) {
		t.Errorf("horizontal progress = %v, want 160 by 16", r)
	}
}

// The meter's bar and value run along the line too: the value starts at the
// top of a vertical bar.
func TestVerticalMeterParts(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;writing-mode:vertical-lr;font:16px Liberation Sans"><meter id=m value=5 max=10></meter></body>`, 300, 300)
	m := byID(t, p, "m")
	bar, ok := p.ControlPart(m, ControlPartMeterBar)
	if !ok || !near(bar.W, 8) || !near(bar.H, 80) {
		t.Fatalf("bar = %v %v, want 8 wide and 80 high", bar, ok)
	}
	var fill Rect
	for _, part := range []string{ControlPartMeterOptimum, ControlPartMeterSuboptimum, ControlPartMeterEvenLess} {
		if r, ok := p.ControlPart(m, part); ok {
			fill = r
		}
	}
	if !near(fill.Y, bar.Y+1) || !near(fill.H, 39) || !near(fill.X, bar.X+1) {
		t.Errorf("value = %v, want 39 high from the top of the bar %v", fill, bar)
	}
}
