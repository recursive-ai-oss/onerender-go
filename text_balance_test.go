package onerender

import "testing"

// text-wrap-style: balance keeps the greedy line count but evens the lines out
// (CSS Text 4 section 5.2): in a box 11 characters wide, "aaa bbb ccc ddd"
// breaks after "bbb" rather than after "ccc".
func TestTextWrapBalanceEvensLines(t *testing.T) {
	page := func(style string) *Page {
		return newTestPage(t, `<body style="margin:0;font:10px/10px monospace"><div style="width:70px;text-wrap:`+style+`">aaa bbb <span id=c>ccc</span> <span id=d>ddd</span></div>`, 800, 600)
	}
	if c := rectOf(t, page("wrap"), "c"); c.Y > 1 {
		t.Errorf("greedy puts ccc on line 2 (y=%v)", c.Y)
	}
	p := page("balance")
	if c := rectOf(t, p, "c"); c.Y < 9 {
		t.Errorf("balanced text keeps ccc on line 1 (y=%v)", c.Y)
	}
	if c, d := rectOf(t, p, "c"), rectOf(t, p, "d"); d.Y != c.Y {
		t.Errorf("ccc and ddd are on different lines: %v %v", c.Y, d.Y)
	}
}
