package onerender

import (
	"fmt"
	"math"
	"testing"
)

// font-variant-caps: unicase sets every character that is not a lowercase
// letter at the small size, digits, spaces and punctuation included, and
// leaves lowercase letters as they are (observed in Chrome, which shows the
// sharp s small too).
func TestUnicaseSmallsEverythingButLowercase(t *testing.T) {
	width := func(caps, text string) float64 {
		p := newTestPage(t, fmt.Sprintf(`<style>body{margin:0;font:32px 'Liberation Serif'}span{font-variant-caps:%s;white-space:pre}</style><span id=s>%s</span>`, caps, text), 600, 100)
		return rectOf(t, p, "s").W
	}
	for _, text := range []string{"A1 .-!", "HELLO, 2026 ß"} {
		if u, s := width("unicase", text), width("all-small-caps", text); math.Abs(u-s) > 0.01 {
			t.Errorf("%q: unicase is %.2f wide, all-small-caps %.2f; every character here is small under both", text, u, s)
		}
	}
	if u, n := width("unicase", "hello"), width("normal", "hello"); math.Abs(u-n) > 0.01 {
		t.Errorf("lowercase under unicase is %.2f wide, normal %.2f", u, n)
	}
	if u, n := width("unicase", "HELLO"), width("normal", "HELLO"); u >= n-1 {
		t.Errorf("capitals under unicase are %.2f wide, normal %.2f: not smaller", u, n)
	}
}
