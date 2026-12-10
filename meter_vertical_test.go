package onerender

import "testing"

// In a vertical writing mode a meter without a native look paints its bar
// down the content box, and its value from the top of the bar, or from the
// bottom in right-to-left text.
func TestVerticalMeterWithoutNativeLookPaintsAlongTheLine(t *testing.T) {
	const head = `<body style="margin:8px;writing-mode:vertical-lr;`
	const tail = `"><meter style="appearance:none" value="0.25" max="1"></meter>`
	bar, val := meterItems(t, head+tail)
	if !(bar.Rect.H > bar.Rect.W) || bar.Rect.W != 8 {
		t.Errorf("bar %v, want 8 wide and taller than wide", bar.Rect)
	}
	if val.Rect.Y != bar.Rect.Y || val.Rect.H != bar.Rect.H/4 || val.Rect.W != bar.Rect.W {
		t.Errorf("value %v in bar %v, want the top quarter", val.Rect, bar.Rect)
	}
	bar, val = meterItems(t, head+"direction:rtl"+tail)
	if val.Rect.Y+val.Rect.H != bar.Rect.Y+bar.Rect.H || val.Rect.H != bar.Rect.H/4 {
		t.Errorf("right-to-left value %v in bar %v, want the bottom quarter", val.Rect, bar.Rect)
	}
}
