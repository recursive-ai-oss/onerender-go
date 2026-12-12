package onerender

import "testing"

// The disclosure triangle of a summary or a list item in a vertical line sits
// at the start of the line, above the text, not where the horizontal rules
// would put it (CSS Lists 3 section 3; HTML Standard rendering section
// 15.5.15).
func TestDisclosureMarkerInVerticalLine(t *testing.T) {
	cases := []struct {
		name, html string
		end        float64 // the triangle ends before this y
	}{
		{"summary vertical-rl", `<body style="margin:0;font:16px/20px 'Liberation Sans';writing-mode:vertical-rl"><details><summary>Summary</summary></details>`, 12},
		{"summary vertical-lr", `<body style="margin:0;font:16px/20px 'Liberation Sans';writing-mode:vertical-lr"><details><summary>Summary</summary></details>`, 12},
		{"list item vertical-rl", `<body style="margin:0;font:16px/20px 'Liberation Sans';writing-mode:vertical-rl"><ul style="margin:0;padding:40px 0;list-style:disclosure-closed outside"><li>Item</li></ul>`, 40},
	}
	for _, c := range cases {
		_, l := paintPage(t, c.html)
		var tri *Item
		for i := 0; i < l.Len(); i++ {
			switch it := l.Item(i); it.Kind {
			case ItemFillPath:
				tri = it
			}
		}
		if tri == nil {
			t.Fatalf("%s: no triangle", c.name)
		}
		if tri.Rect.Y < 0 || tri.Rect.Y+tri.Rect.H > c.end {
			t.Errorf("%s: triangle spans y %v to %v, want it inside 0 to %v at the start of the line", c.name, tri.Rect.Y, tri.Rect.Y+tri.Rect.H, c.end)
		}
	}
}
