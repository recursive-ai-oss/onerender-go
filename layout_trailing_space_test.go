package onerender

import "testing"

// A collapsible space that ends a block is removed before the text is
// shaped, so a kerning pair with it cannot narrow the word before it.
func TestTrailingSpaceDoesNotKernLastWord(t *testing.T) {
	const css = `<style>.f{float:left;font:bold 32px Liberation Sans}</style>`
	base := rectOf(t, regressPage(t, css+`<div id=f class=f>PA</div>`, 400, 200), "f").W
	for _, body := range []string{`<div id=f class=f>PA </div>`, `<div id=f class=f> PA </div>`, `<div id=f class=f><span> PA </span></div>`} {
		if got := rectOf(t, regressPage(t, css+body, 400, 200), "f").W; !near(got, base) {
			t.Errorf("%s: width %v, want %v", body, got, base)
		}
	}
}
