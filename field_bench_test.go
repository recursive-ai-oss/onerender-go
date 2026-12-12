package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// fieldAnimPage is a list of n rows below a single-line field and a spinner
// that turns for ever.
func fieldAnimPage(n int, anim bool) string {
	if !anim {
		return scaleListHTML(n)
	}
	return strings.Replace(scaleListHTML(n), `<ul`, `<style>@keyframes spin{to{transform:rotate(360deg)}}#sp{width:20px;height:20px;background:red;animation:spin 1s linear infinite}</style><div id=sp></div><ul`, 1)
}

// BenchmarkFieldBesideAnimation paints the frames of a focused single-line
// field (a caret blink, a typed character) on a page whose rows are not
// involved while an animation runs elsewhere.
func BenchmarkFieldBesideAnimation(b *testing.B) {
	for _, n := range []int{1000, 20000} {
		for _, what := range []string{"blink", "type", "blink-still", "type-still"} {
			b.Run(fmt.Sprintf("%s/%d", what, n), func(b *testing.B) {
				anim := !strings.HasSuffix(what, "-still")
				what := strings.TrimSuffix(what, "-still")
				p := newTestPage(b, fieldAnimPage(n, anim), 800, 600)
				p.Focus(byID(b, p, "f"), FocusOptions{FromKeyboard: true})
				l := NewDisplayList()
				now := 0.0
				step := func(i int) {
					now += 500
					p.SetTime(now)
					if what == "type" {
						if i%2 == 0 {
							p.KeyDown(KeyInput{Key: "Backspace"})
						} else {
							p.KeyDown(KeyInput{Key: "x"})
						}
					}
					p.Layout()
					paintFrame(b, p, l)
				}
				for i := range 4 {
					step(i)
				}
				b.ReportAllocs()
				i := 0
				for b.Loop() {
					i++
					step(i)
				}
			})
		}
	}
}
