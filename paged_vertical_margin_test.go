package onerender

import "testing"

// textFragment returns the first text fragment under f.
func textFragment(f *Fragment) *Fragment {
	if f == nil {
		return nil
	}
	stack := []*Fragment{f}
	for len(stack) > 0 {
		c := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if c.Kind == FragText {
			return c
		}
		for i := len(c.Children) - 1; i >= 0; i-- {
			stack = append(stack, c.Children[i])
		}
	}
	return nil
}

// A margin box takes the writing mode of the root element like the other
// inherited text properties, and its own writing-mode declaration wins: its
// text runs down the box when the mode is vertical.
func TestMarginBoxWritingMode(t *testing.T) {
	for _, tc := range []struct {
		name, css string
		vertical  bool
	}{
		{"horizontal", "", false},
		{"root", "html{writing-mode:vertical-rl}", true},
		{"own", "@page{@right-middle{writing-mode:vertical-lr}}", true},
		{"own over root", "html{writing-mode:vertical-rl}@page{@right-middle{writing-mode:horizontal-tb}}", false},
	} {
		_, d := paginate(t, `<style>`+tc.css+`@page{size:300px 200px;margin:40px;@right-middle{content:"Side text";font:14px Liberation Sans}}</style>x`, PagedOptions{})
		tf := textFragment(marginBox(t, d, 0, "right-middle").Content)
		if tf == nil {
			t.Errorf("%s: no text in the margin box", tc.name)
			continue
		}
		if got := tf.H > tf.W; got != tc.vertical {
			t.Errorf("%s: text is %vx%v, vertical = %v want %v", tc.name, tf.W, tf.H, got, tc.vertical)
		}
	}
}
