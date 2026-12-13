package onerender

import "testing"

// A point in the gap between side-by-side boxes, or in the padding of their
// row, takes the box beside it along the row, not the first box of the band.
func TestCaretFromPointInRowTakesBoxUnderIt(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/20px 'Liberation Sans'"><div style="display:flex;gap:40px;width:400px;padding:0 0 30px">
<div id=a style="width:100px">aaaa</div><div id=b style="width:100px">bbbb</div><div id=c style="width:100px">cccc</div></div></body>`, 500, 200)
	for _, c := range []struct {
		x    float64
		id   string
		note string
	}{{10, "a", "over a"}, {150, "b", "gap right of a, nearer b"}, {110, "a", "gap nearer a"}, {290, "c", "over c"}, {265, "c", "gap nearer c"}, {395, "c", "right of the last box"}} {
		car, ok := p.CaretFromPoint(c.x, 8)
		if !ok || !car.InText {
			t.Fatalf("%s: no text caret: %+v", c.note, car)
		}
		if want := byID(t, p, c.id); car.Element != want {
			t.Errorf("%s (x=%v): caret in %v, want %s (%v)", c.note, c.x, car.Element, c.id, want)
		}
	}
}
