package onerender

import "testing"

// touch-action resolves to its initial value when the declaration does not fit
// the grammar (Pointer Events 3: a direction group at most once), and a valid
// combination is written in the grammar's order.
func TestTouchActionResolvedValue(t *testing.T) {
	cases := []struct{ decl, want string }{
		{"", "auto"},
		{"touch-action:none", "none"},
		{"touch-action:manipulation", "manipulation"},
		{"touch-action:pan-y pan-x", "pan-x pan-y"},
		{"touch-action:pinch-zoom pan-left pan-down", "pan-left pan-down pinch-zoom"},
		{"touch-action:pan-x pan-left", "auto"},
		{"touch-action:none pan-x", "auto"},
		{"touch-action:pan-x pan-x", "auto"},
		{"touch-action:pan-x pan-y pinch-zoom pan-up", "auto"},
		{"touch-action:bogus", "auto"},
	}
	for _, c := range cases {
		p := newTestPage(t, `<div id=a style="`+c.decl+`">x</div>`, 400, 200)
		if got, _ := p.ResolvedValue(byID(t, p, "a"), "", "touch-action"); got != c.want {
			t.Errorf("%q: touch-action resolves to %q, want %q", c.decl, got, c.want)
		}
	}
}

// zoom resolves to the factor as a number: a percentage divides by 100, and
// normal, zero, negative and unknown values are the initial 1.
func TestZoomResolvedValue(t *testing.T) {
	cases := []struct{ decl, want string }{
		{"", "1"},
		{"zoom:1.5", "1.5"},
		{"zoom:50%", "0.5"},
		{"zoom:normal", "1"},
		{"zoom:0", "1"},
		{"zoom:-1", "1"},
		{"zoom:reset", "1"},
	}
	for _, c := range cases {
		p := newTestPage(t, `<div id=a style="`+c.decl+`">x</div>`, 400, 200)
		if got, _ := p.ResolvedValue(byID(t, p, "a"), "", "zoom"); got != c.want {
			t.Errorf("%q: zoom resolves to %q, want %q", c.decl, got, c.want)
		}
	}
}
