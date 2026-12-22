package onerender

import (
	"slices"
	"testing"
)

// A modal dialog in a shadow tree does not block what is slotted into it: the
// dialog's subtree is its flat tree (HTML Standard, blocked by a modal
// dialog).
func TestModalInShadowTreeKeepsSlottedContent(t *testing.T) {
	for _, c := range []struct{ name, shadow, light string }{
		{"slot", `<dialog id=d open><slot></slot></dialog>`, `<button id=b>in</button>`},
		{"nested host", `<dialog id=d open><div><slot></slot></div></dialog>`, `<div><template shadowrootmode=open><p><slot></slot></p></template><button id=b>in</button></div>`},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newTestPage(t, `<!doctype html><button id=out>out</button><div id=host><template shadowrootmode=open>`+c.shadow+`</template>`+c.light+`</div>`, 400, 300)
			if err := p.ShowModal(byID(t, p, "d")); err != nil {
				t.Fatal(err)
			}
			p.Layout()
			var clicked []string
			for _, id := range []string{"b", "out"} {
				n := byID(t, p, id)
				p.AddEventListener(n, "click", func(*Event) { clicked = append(clicked, id) }, ListenerOptions{})
				r := p.Rects(n)[0]
				x, y := r.X+r.W/2, r.Y+r.H/2
				p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
				p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
			}
			if !slices.Equal(clicked, []string{"b"}) {
				t.Errorf("clicked %v, want only the slotted button", clicked)
			}
			if p.Inert(byID(t, p, "b")) || !p.Inert(byID(t, p, "out")) {
				t.Errorf("inert: slotted %v, outside %v", p.Inert(byID(t, p, "b")), p.Inert(byID(t, p, "out")))
			}
			p.Focus(byID(t, p, "b"), FocusOptions{})
			if got := p.Focused(); got != byID(t, p, "b") {
				t.Errorf("focus went to %v, want the slotted button", got)
			}
			p.Focus(byID(t, p, "out"), FocusOptions{})
			if got := p.Focused(); got == byID(t, p, "out") {
				t.Error("the button outside the dialog took focus")
			}
		})
	}
}
