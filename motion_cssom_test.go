package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

// The shorthands of scroll-driven animations read back as their longhands.
func TestTimelineShorthandsResolve(t *testing.T) {
	doc, err := onehtml.ParseBytes([]byte(`<html><head><style>
#a{animation-range:entry 10% exit 20px;view-timeline:--v inline 10px 20px}
#b{animation-range:contain;scroll-timeline:--s x}
#c{animation-range:normal 20%, 10px 30px}
</style></head><body><div id="a"></div><div id="b"></div><div id="c"></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: 300, Height: 200})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	get := func(id, prop string) string {
		for n := range doc.Nodes() {
			if v, ok := n.Get("id"); ok && v == id {
				s, _ := p.ResolvedValue(p.NodeOf(n), "", prop)
				return s
			}
		}
		return "?"
	}
	for _, c := range []struct{ id, prop, want string }{
		{"a", "animation-range-start", "entry 10%"},
		{"a", "animation-range-end", "exit 20px"},
		{"a", "animation-range", "entry 10% exit 20px"},
		{"a", "view-timeline-name", "--v"},
		{"a", "view-timeline-axis", "inline"},
		{"a", "view-timeline-inset", "10px 20px"},
		{"b", "animation-range-start", "contain"},
		{"b", "animation-range-end", "contain"},
		{"b", "scroll-timeline-axis", "x"},
		{"c", "animation-range-start", "normal, 10px"},
		{"c", "animation-range-end", "20%, 30px"},
	} {
		if got := get(c.id, c.prop); got != c.want {
			t.Errorf("#%s %s = %q, want %q", c.id, c.prop, got, c.want)
		}
	}
}
