package onerender

import "testing"

// The resolved style of ::placeholder and ::selection is readable under the
// spellings a host may use for a pseudo-element.
func TestResolvedValueOfHighlightPseudos(t *testing.T) {
	p := newTestPage(t, `<style>input::placeholder{color:red;font-style:italic}input::selection{background:yellow;color:black}</style>`+
		`<input id=i placeholder="x" size=20>`, 400, 100)
	id := byID(t, p, "i")
	for _, c := range []struct{ pseudo, prop, want string }{
		{"::placeholder", "color", "rgb(255, 0, 0)"},
		{":placeholder", "font-style", "italic"},
		{"placeholder", "color", "rgb(255, 0, 0)"},
		{"::selection", "background-color", "rgb(255, 255, 0)"},
		{":selection", "color", "rgb(0, 0, 0)"},
		{"selection", "background-color", "rgb(255, 255, 0)"},
	} {
		if got, ok := p.ResolvedValue(id, c.pseudo, c.prop); !ok || got != c.want {
			t.Errorf("%q %s = %q (%v), want %q", c.pseudo, c.prop, got, ok, c.want)
		}
	}
}

// An element without the pseudo-element still has a resolved style for it:
// an input with no placeholder reads the colour and style of its own text,
// and a selection nothing styles has a transparent background and the
// element's text colour.
func TestResolvedValueOfAbsentHighlightPseudos(t *testing.T) {
	p := newTestPage(t, `<style>input::placeholder{color:red;font-style:italic}textarea::placeholder{color:blue}input::selection{background:yellow;color:black}</style>`+
		`<input id=a placeholder="x"><input id=b value="select me"><textarea id=c placeholder="ta"></textarea>`, 400, 100)
	for _, c := range []struct{ id, pseudo, prop, want string }{
		{"b", "::placeholder", "color", "rgb(0, 0, 0)"},
		{"b", "::placeholder", "font-style", "normal"},
		{"b", "::selection", "background-color", "rgb(255, 255, 0)"},
		{"c", "::placeholder", "color", "rgb(0, 0, 255)"},
		{"c", "::selection", "background-color", "rgba(0, 0, 0, 0)"},
		{"c", "::selection", "color", "rgb(0, 0, 0)"},
	} {
		if got, ok := p.ResolvedValue(byID(t, p, c.id), c.pseudo, c.prop); !ok || got != c.want {
			t.Errorf("%s %q %s = %q (%v), want %q", c.id, c.pseudo, c.prop, got, ok, c.want)
		}
	}
}
