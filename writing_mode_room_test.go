package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

// A box of the other writing mode takes its room along the container's block
// axis from the limits of the boxes above it (Writing Modes 4 section 7.3.1).
// Every change of such a limit must give the geometry a full layout gives,
// however far above the box it lies and however many unchanged boxes between
// keep cached results.
func TestOrthogonalRoomFollowsLimitChanges(t *testing.T) {
	const island = `<div style="width:120px;writing-mode:vertical-lr">epsilon zeta eta theta iota kappa lambda</div>`
	cases := []struct {
		name, src string
		path      []int
		attr, val string
	}{
		{"max-height grows", `<body><section style="max-height:30px"><div><div>` + island + `</div></div></section></body>`, []int{0, 0}, "style", "max-height:90px"},
		{"max-height removed", `<body><section style="max-height:30px;overflow:auto"><div><div>` + island + `</div></div></section></body>`, []int{0, 0}, "style", "overflow:auto"},
		{"scroller height grows", `<body><section style="overflow:auto;height:30px"><div><div>` + island + `</div></div></section></body>`, []int{0, 0}, "style", "overflow:auto;height:90px"},
		{"scroller becomes visible", `<body><section style="overflow:auto;height:30px"><div><div>` + island + `</div></div></section></body>`, []int{0, 0}, "style", "height:30px"},
		{"parent height fixed", `<body><section><div><div>` + island + `</div></div></section></body>`, []int{0, 0, 0}, "style", "height:40px"},
		{"percentage limit follows its basis", `<body><section style="height:40px"><div style="overflow:auto;max-height:50%"><div>` + island + `</div></div></section></body>`, []int{0, 0}, "style", "height:160px"},
		{"grid row grows", `<body><div style="display:grid;grid-template-rows:40px;grid-template-columns:auto auto"><div><div>` + island + `</div></div><p>x</p></div></body>`, []int{0, 0}, "style", "display:grid;grid-template-rows:140px;grid-template-columns:auto auto"},
		{"flex container height grows", `<body><div style="display:flex;height:40px"><div><div>` + island + `</div></div><p>x</p></div></body>`, []int{0, 0}, "style", "display:flex;height:140px"},
		{"parent contained", `<body><section><div><div>` + island + `</div></div></section></body>`, []int{0, 0, 0}, "style", "contain:size"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			edit := func(ed *onehtml.Editor, d *onehtml.Document) {
				_ = ed.SetAttribute(nodeAt(d, c.path), c.attr, c.val)
			}
			if diff := editDiff(t, c.src, edit); diff != "" {
				t.Fatal(diff)
			}
		})
	}
}

// The viewport is the room of a box of the other writing mode that no
// ancestor limits, so resizing it must lay such boxes out again even when
// the boxes between are unchanged.
func TestOrthogonalRoomFollowsViewport(t *testing.T) {
	const src = `<body><section><div><div><div style="width:120px;writing-mode:vertical-lr">epsilon zeta eta theta iota kappa lambda mu nu xi omicron</div></div></div></section></body>`
	fonts := loadTestFonts(t)
	inc := NewPage(Options{Width: 480, Height: 360, Fonts: fonts})
	if err := inc.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	inc.Layout()
	inc.SetViewport(480, 120)
	inc.Layout()
	full := NewPage(Options{Width: 480, Height: 120, Fonts: fonts})
	if err := full.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	full.Layout()
	if a, b := dumpGeometry(inc), dumpGeometry(full); a != b {
		t.Fatal(firstDiff(a, b))
	}
}
