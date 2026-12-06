package onerender

import "testing"

// rem follows the root element's font size, not 16px, and the builder front
// end reads units the same way a style sheet does.
func TestRelativeUnitsRootFontAndBuilder(t *testing.T) {
	p := newTestPage(t, `<style>html{font-size:20px} #a{width:60px;height:60px;border-radius:0.5rem;box-shadow:0.5rem 0.5rem 0.5rem red;clip-path:inset(0 round 0.5rem)}</style><div id=a></div>`, 100, 100)
	st := p.Tree().Style(byID(t, p, "a"))
	if got := st.BorderRadius[0][0].Resolve(60); got != 10 {
		t.Errorf("border-radius 0.5rem under a 20px root = %v, want 10", got)
	}
	if got := st.Paint.BoxShadow[0].X; got != 10 {
		t.Errorf("box-shadow offset 0.5rem under a 20px root = %v, want 10", got)
	}

	b := NewBuilder(Options{Width: 100, Height: 100, Fonts: loadTestFonts(t)})
	body := shell(t, b)
	div, _ := b.AddElement(body, "div")
	b.SetProperty(div, "display", "block")
	b.SetProperty(div, "width", "60px")
	b.SetProperty(div, "height", "60px")
	b.SetProperty(div, "border-radius", "calc(0.5rem + 2px)")
	b.SetProperty(div, "outline", "2px solid red")
	b.SetProperty(div, "outline-offset", "10vw")
	if _, err := b.Flush(); err != nil {
		t.Fatal(err)
	}
	bs := b.Page().Tree().Style(b.NodeID(div))
	if got := bs.BorderRadius[0][0].Resolve(60); got != 10 {
		t.Errorf("builder border-radius = %v, want 10", got)
	}
	if got := bs.Paint.Outline.Offset; got != 10 {
		t.Errorf("builder outline-offset = %v, want 10", got)
	}
}
