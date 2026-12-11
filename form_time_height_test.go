package onerender

import (
	"fmt"
	"math"
	"testing"
)

// A time input's row is as tall as the browsers': the clock button is 1.05
// times the font size plus six pixels, and the row is four pixels taller
// (observed in Chrome at these sizes in both default families).
func TestTimeInputRowHeights(t *testing.T) {
	want := []struct{ fs, h float64 }{{12, 22.59}, {13.33, 23.98}, {16, 26.80}, {20, 31}}
	for _, fam := range []string{"Liberation Sans", "Carlito"} {
		for _, w := range want {
			p := newTestPage(t, fmt.Sprintf(`<style>body{margin:0}input{font:%gpx '%s'}</style><input id=a type=time>`, w.fs, fam), 400, 200)
			if h := rectOf(t, p, "a").H; math.Abs(h-w.h) > 0.02 {
				t.Errorf("%s %gpx: time input is %.3f tall, want %.2f", fam, w.fs, h, w.h)
			}
		}
	}
}
