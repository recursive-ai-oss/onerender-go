package onerender

import "testing"

// A picture of generated content that cannot be had takes no room and shows no
// icon, unlike an img of the document with no alt attribute.
func TestMissingGeneratedImageShowsNothing(t *testing.T) {
	const text = `<div id=a><span>Inner</span></div>`
	width := func(css, body string) (Rect, Rect) {
		p := newTestPage(t, `<style>span{display:inline-block}`+css+`</style>`+body, 400, 200)
		a, _ := p.BoundingClientRect(byID(t, p, "a"))
		s, _ := p.BoundingClientRect(p.tree.nodes[byID(t, p, "a")].last)
		return a, s
	}
	wantA, wantS := width(``, text)
	gotA, gotS := width(`#a::before{content:url(missing.png)}`, text)
	if gotA != wantA || gotS != wantS {
		t.Errorf("with a missing ::before picture %v %v, want %v %v", gotA, gotS, wantA, wantS)
	}
	if _, s := width(``, `<div id=a><img src=missing.png><span>Inner</span></div>`); s.X != wantS.X+16 {
		t.Errorf("after a missing img the text is at %v, want %v", s.X, wantS.X+16)
	}
}
