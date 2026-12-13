package onerender

import "testing"

// A border colour left at its initial value is the currentcolor keyword, and
// border: inherit passes the keyword on, so the child's border follows the
// child's own text colour (CSS Color 4 section 4.4).
func TestBorderInheritKeepsCurrentColorKeyword(t *testing.T) {
	p := newTestPage(t, `<style>p{margin:0;border:none}em{display:block;color:red;border-color:inherit;border-style:solid}</style><p><em id=e>x</em></p>`, 300, 200)
	c := p.tree.nodes[byID(t, p, "e")].style.BorderColor[0]
	if !(c.R > 0.5 && c.G < 0.5) {
		t.Errorf("border colour %v does not follow the child's red text", c)
	}
}

// A drawn parent border passes its computed colour on to border: inherit
// (CSS 2.2 section 6.2.1).
func TestBorderInheritKeepsParentColour(t *testing.T) {
	p := newTestPage(t, `<style>p{margin:0;border:5px solid}em{display:block;color:red;border:inherit}</style><p><em id=e>x</em></p>`, 300, 200)
	c := p.tree.nodes[byID(t, p, "e")].style.BorderColor[0]
	if c.R > 0.5 && c.G < 0.5 {
		t.Errorf("border colour %v follows the child's red text", c)
	}
}
