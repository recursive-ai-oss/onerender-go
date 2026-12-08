package onerender

import "testing"

// border: inherit takes the parent's computed colour, not the child's own
// text colour (CSS 2.2 section 6.2.1).
func TestBorderInheritKeepsParentColour(t *testing.T) {
	p := newTestPage(t, `<style>p{margin:0;border:5px solid}em{display:block;color:red;border:inherit}</style><p><em id=e>x</em></p>`, 300, 200)
	c := p.tree.nodes[byID(t, p, "e")].style.BorderColor[0]
	if c.R > 0.5 && c.G < 0.5 {
		t.Errorf("border colour %v follows the child's red text", c)
	}
}
