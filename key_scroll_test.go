package onerender

import "testing"

const keyScrollDoc = `<!doctype html><body style="margin:0">
<div id=outer style="height:150px;overflow:auto">
<div id=sc style="height:100px;overflow:auto"><div id=in style="height:400px">text</div></div>
<div style="height:200px"></div></div>
<button id=b>b</button><div style="height:2000px"></div>`

func TestScrollingKeysAfterAPressOnPlainContent(t *testing.T) {
	for _, touch := range []bool{false, true} {
		p := newTestPage(t, keyScrollDoc, 400, 300)
		sc, outer, root := byID(t, p, "sc"), byID(t, p, "outer"), p.Tree().Root()
		at := func(what string, a, b, c float64) {
			t.Helper()
			_, y := p.ScrollOffset(sc)
			_, oy := p.ScrollOffset(outer)
			_, ry := p.ScrollOffset(root)
			if y != a || oy != b || ry != c {
				t.Fatalf("touch=%v %s: scrolled %v %v %v, want %v %v %v", touch, what, y, oy, ry, a, b, c)
			}
		}
		key := func(k string, m Modifiers) {
			p.KeyDown(KeyInput{Key: k, Modifiers: m})
			p.KeyUp(KeyInput{Key: k, Modifiers: m})
		}
		kind := PointerMouse
		if touch {
			kind = PointerTouch
		}
		p.Pointer(PointerInput{Action: PointerDown, X: 50, Y: 50, PointerType: kind})
		p.Pointer(PointerInput{Action: PointerUp, X: 50, Y: 50, PointerType: kind})
		key("ArrowDown", 0)
		at("ArrowDown", 40, 0, 0)
		key("ArrowUp", 0)
		at("ArrowUp", 0, 0, 0)
		key("PageDown", 0)
		at("PageDown", 87, 0, 0)
		key(" ", ModShift)
		at("Shift+Space", 0, 0, 0)
		key(" ", 0)
		at("Space", 87, 0, 0)
		key("PageUp", 0)
		at("PageUp", 0, 0, 0)
		key("End", 0)
		at("End", 300, 0, 0)
		// At its end the container hands the key to the next one out.
		key("ArrowDown", 0)
		at("ArrowDown at the end", 300, 40, 0)
		key("End", 0)
		at("End of the outer", 300, 150, 0)
		key("ArrowDown", 0)
		at("ArrowDown at both ends", 300, 150, 40)
		key("Home", 0)
		at("Home", 0, 150, 40)
		// A focused element comes before the pressed node.
		p.Focus(byID(t, p, "b"), FocusOptions{})
		key("ArrowDown", 0)
		at("ArrowDown with focus", 0, 150, 80)
	}
}

func TestScrollingKeysChainOutOfAFrame(t *testing.T) {
	p := NewPage(Options{Width: 400, Height: 300, Documents: func(string) (string, bool) {
		return `<body style="margin:0"><div style="height:200px">x</div>`, true
	}})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><iframe id=f src=a style="height:100px;border:0;display:block"></iframe><div style="height:2000px"></div>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	p.Pointer(PointerInput{Action: PointerDown, X: 20, Y: 20})
	p.Pointer(PointerInput{Action: PointerUp, X: 20, Y: 20})
	c := p.FrameDocument(byID(t, p, "f"))
	p.KeyDown(KeyInput{Key: "End"})
	if _, y := c.ScrollOffset(c.Tree().Root()); y != 100 {
		t.Fatalf("frame scrolled %v, want 100", y)
	}
	p.KeyDown(KeyInput{Key: "ArrowDown"})
	if _, y := p.ScrollOffset(p.Tree().Root()); y != 40 {
		t.Fatalf("embedder scrolled %v, want 40", y)
	}
}
