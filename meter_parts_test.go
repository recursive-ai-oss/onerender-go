package onerender

import "testing"

func meterItems(t *testing.T, html string) (bar, val Item) {
	t.Helper()
	p := NewPage(Options{Width: 300, Height: 100, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, html)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var found []Item
	for _, it := range l.Items() {
		if it.Kind == ItemFillRoundedRect && it.Rect.Y >= 8 && it.Rect.H > 0 {
			found = append(found, it)
		}
	}
	if len(found) != 2 {
		t.Fatalf("%d filled parts, want the bar and the value", len(found))
	}
	return found[0], found[1]
}

// A meter without a native look still draws its bar, half as thick as the
// content box and centred, and its value over the inline start by the
// value's share, in the colour of the region (HTML Standard section 15.5.8).
func TestMeterWithoutAppearanceDrawsItsParts(t *testing.T) {
	bar, val := meterItems(t, `<body style="margin:8px;font:14px/20px Liberation Sans"><meter style="appearance:none;display:block;width:100px" min=0 max=100 low=30 high=70 optimum=80 value=90></meter>`)
	if bar.Rect != (Rect{8, 12, 100, 7}) {
		t.Errorf("bar %v", bar.Rect)
	}
	if val.Rect != (Rect{8, 12, 90, 7}) {
		t.Errorf("value %v", val.Rect)
	}
	if val.Paint.Kind != PaintLinear || bar.Paint.Kind != PaintLinear {
		t.Errorf("the user-agent look is a gradient: %v %v", bar.Paint.Kind, val.Paint.Kind)
	}
}

// An author background on the parts replaces the gradients and a height on
// the bar replaces its default thickness.
func TestMeterPartsTakeAuthorStyle(t *testing.T) {
	bar, val := meterItems(t, `<style>meter::-webkit-meter-bar{background:#ddd;height:14px}meter::-webkit-meter-optimum-value{background:#0a0}</style>
<body style="margin:8px;font:14px/20px Liberation Sans"><meter style="appearance:none;display:block;width:120px;height:14px" min=0 max=100 low=30 high=70 optimum=80 value=90></meter>`)
	if bar.Rect != (Rect{8, 8, 120, 14}) || bar.Paint.Color != rgb8(0xdd, 0xdd, 0xdd) {
		t.Errorf("bar %v %v", bar.Rect, bar.Paint.Color)
	}
	if val.Rect != (Rect{8, 8, 108, 14}) || val.Paint.Color != rgb8(0, 0xaa, 0) {
		t.Errorf("value %v %v", val.Rect, val.Paint.Color)
	}
}
