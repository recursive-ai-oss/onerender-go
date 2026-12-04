package onerender

import "testing"

// Hiding an element below a column spanner that sits inside plain blocks
// relayouts like a full layout of the edited document.
func TestIncrementalNestedSpannerHide(t *testing.T) {
	src := `<head><style>.q::before{content:"q"}</style></head><body><ul style="columns:2;height:80px"><div><p style="column-span:all"><span>gamma</span><span class=q style="min-height:30px"></span></p></div></ul></body>`
	// body > ul > div > p > second span
	if d := editDiff(t, src, setStyleAt([]int{1, 0, 0, 0, 1}, "display:none")); d != "" {
		t.Fatal(d)
	}
}
