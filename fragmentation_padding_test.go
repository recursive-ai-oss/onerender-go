package onerender

import "testing"

// A block with nothing but border or padding has no break opportunity inside
// it, so columns do not cut it: it stays in the column it starts in and
// overflows (CSS Fragmentation 3 section 4.1; observed in browsers). A block
// whose height is content area is cut as usual.
func TestPaddingOnlyBlockIsNotCutByColumns(t *testing.T) {
	const head = `<style>body{margin:0}article{height:100px;column-gap:0;columns:3 40px;width:120px;column-fill:auto}#d{background:orange;`
	cases := []struct {
		name, style string
		want        []Rect
	}{
		{"padding", "padding-top:200px", []Rect{{0, 0, 40, 200}}},
		{"border", "border-top:200px solid orange", []Rect{{0, 0, 40, 200}}},
		{"height", "height:200px", []Rect{{0, 0, 40, 100}, {40, 0, 40, 100}}},
	}
	for _, c := range cases {
		p := newTestPage(t, head+c.style+`}</style><article><div id=d></div></article>`, 800, 600)
		got := p.Rects(byID(t, p, "d"))
		if len(got) != len(c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: %v, want %v", c.name, got, c.want)
				break
			}
		}
	}
}
