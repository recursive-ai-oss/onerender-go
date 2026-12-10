package onerender

import "testing"

// Content inside a canvas's fallback can take focus although a scripted
// canvas does not render it (HTML Standard section 4.12.5), unless author
// styles hide it.
func TestCanvasFallbackFocus(t *testing.T) {
	p := NewPage(Options{Width: 200, Height: 100, Fonts: loadTestFonts(t), Scripting: true})
	html := `<body style="margin:0"><button id=before>b</button>
<canvas id=c width=50 height=20>
 <button id=b>x</button> <a id=a href="#t">l</a> <div id=d tabindex=0>d</div>
 <button id=gone style="display:none">g</button>
 <span style="display:none"><button id=deep>d</button></span>
 <button id=hid style="visibility:hidden">h</button>
 <div id=wrap style="visibility:hidden"><button id=shown style="visibility:visible">s</button></div>
 <button id=dis disabled>x</button>
</canvas><button id=after>a</button>`
	if err := p.LoadDocument(parseHTML(t, html)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	want := map[string]bool{"b": true, "a": true, "d": true, "gone": false, "deep": false, "hid": false, "shown": true, "dis": false}
	for id, w := range want {
		if got := p.Focusable(byID(t, p, id)); got != w {
			t.Errorf("Focusable(%s) = %v, want %v", id, got, w)
		}
	}
	var order []string
	for _, n := range p.TabOrder() {
		v, _ := p.Tree().Attr(n, "id")
		order = append(order, v)
	}
	if got := fmtIDs(order); got != "before b a d shown after" {
		t.Errorf("tab order %q", got)
	}
	if !p.Focus(byID(t, p, "b"), FocusOptions{}) || p.Focused() != byID(t, p, "b") {
		t.Error("focus() on fallback content failed")
	}
}

func fmtIDs(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += " "
		}
		out += v
	}
	return out
}
