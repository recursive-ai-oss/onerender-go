package onerender

import "testing"

const vtTransformPage = `<style>body{margin:0}
.card{position:absolute;top:20px;left:20px;width:100px;height:60px;view-transition-name:card;opacity:.5;transform:rotate(0deg)}
.card.moved{left:220px;width:200px;height:100px;transform:rotate(10deg);opacity:1}</style><div id=a class=card></div>`

// A group sits at the element's layout box and keeps the element's transform;
// the image is as wide as the group and keeps the captured aspect ratio.
func TestViewTransitionCapturesLayoutBoxAndTransform(t *testing.T) {
	p := animTestPage(t, vtTransformPage)
	p.StartViewTransition(func() error {
		motionSetAttr(t, p, "a", "class", "card moved")
		return nil
	}, ViewTransitionOptions{})
	g, nw := "view-transition-group(card)", "view-transition-new(card)"
	p.SetTime(0)
	if got, want := vtVal(t, p, g, "transform"), "matrix(1, 0, 0, 1, 20, 20)"; got != want {
		t.Errorf("t=0 transform %q, want %q", got, want)
	}
	if got, want := vtVal(t, p, nw, "height"), "50px"; got != want {
		t.Errorf("t=0 new image height %q, want %q", got, want)
	}
	p.SetTime(249)
	if got, want := vtVal(t, p, g, "transform"), "matrix(0.984808, 0.173647, -0.173647, 0.984808, 219.998289, 20)"; got != want {
		t.Errorf("t=249 transform %q, want %q", got, want)
	}
}

// The old and new images fill the group's width, and the offsets the group
// has left over are their used inset (CSS View Transitions 1 section 3.6.1).
func TestViewTransitionImageInset(t *testing.T) {
	p := animTestPage(t, `<style>body{margin:0}.card{position:absolute;top:20px;left:20px;width:100px;height:60px;view-transition-name:card}
.card.moved{width:50px;height:200px}</style><div id=a class=card></div>`)
	p.StartViewTransition(func() error {
		motionSetAttr(t, p, "a", "class", "card moved")
		return nil
	}, ViewTransitionOptions{})
	p.SetTime(0)
	for _, c := range []struct{ pseudo, prop, want string }{
		{"view-transition-old(card)", "inset", "0px"},
		{"view-transition-old(card)", "object-fit", "fill"},
		{"view-transition-new(card)", "width", "100px"},
		{"view-transition-new(card)", "height", "400px"},
		{"view-transition-new(card)", "inset", "0px 0px -340px"},
	} {
		if got := vtVal(t, p, c.pseudo, c.prop); got != c.want {
			t.Errorf("%s %s = %q, want %q", c.pseudo, c.prop, got, c.want)
		}
	}
}

// A modal dialog's backdrop has an overlay of its own: it enters with the
// dialog's starting style and, once closed, stays through its transition.
func TestModalDialogBackdropTransitions(t *testing.T) {
	p := animTestPage(t, `<style>dialog{margin:0;padding:0;border:0;width:100px;height:40px;opacity:0;transition:opacity 1s linear,display 1s allow-discrete,overlay 1s allow-discrete}
dialog[open]{opacity:1}@starting-style{dialog[open]{opacity:0}}
dialog::backdrop{background:rgba(0,0,0,0);transition:background-color 1s linear,display 1s allow-discrete,overlay 1s allow-discrete}
dialog[open]::backdrop{background:rgba(0,0,0,.5)}@starting-style{dialog[open]::backdrop{background:rgba(0,0,0,0)}}</style><dialog id=d></dialog>`)
	d := byID(t, p, "d")
	val := func(ms float64, pseudo, prop string) string {
		p.SetTime(ms)
		p.Layout()
		v, _ := p.ResolvedValue(d, pseudo, prop)
		return v
	}
	p.SetTime(0)
	motionSetAttr(t, p, "d", "open", "")
	if err := p.ShowModal(d); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		ms           float64
		pseudo, prop string
		want         string
	}{
		{0, "", "overlay", "auto"},
		{0, "backdrop", "background-color", "rgba(0, 0, 0, 0)"},
		{250, "backdrop", "background-color", "rgba(0, 0, 0, 0.125)"},
		{1000, "backdrop", "background-color", "rgba(0, 0, 0, 0.5)"},
	} {
		if got := val(c.ms, c.pseudo, c.prop); got != c.want {
			t.Errorf("open t=%v %s %s = %q, want %q", c.ms, c.pseudo, c.prop, got, c.want)
		}
	}
	p.SetTime(2000)
	ed := p.doc.Edit()
	if err := ed.RemoveAttribute(p.doc.ElementByID("d"), "open"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.CloseModal(d)
	for _, c := range []struct {
		ms           float64
		pseudo, prop string
		want         string
	}{
		{2000, "", "overlay", "auto"},
		{2500, "backdrop", "background-color", "rgba(0, 0, 0, 0.25)"},
		{2500, "", "overlay", "auto"},
		{3000, "", "overlay", "none"},
	} {
		if got := val(c.ms, c.pseudo, c.prop); got != c.want {
			t.Errorf("close t=%v %s %s = %q, want %q", c.ms, c.pseudo, c.prop, got, c.want)
		}
	}
}
