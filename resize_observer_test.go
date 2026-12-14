package onerender

import "testing"

func TestResizeObserver(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=a style="width:50%;height:50px;padding:10px 20px;border:5px solid"></div><div id=z style="width:0;height:0"></div>`, 400, 300)
	a, z := byID(t, p, "a"), byID(t, p, "z")
	content, border := p.NewResizeObserver(), p.NewResizeObserver()
	content.Observe(a, ResizeContentBox)
	border.Observe(a, ResizeBorderBox)
	content.Observe(z, ResizeContentBox)

	es := content.Poll()
	if len(es) != 1 || es[0].Target != a || es[0].Width != 200 || es[0].Height != 50 || es[0].ContentLeft != 20 || es[0].ContentTop != 10 {
		t.Fatalf("first content poll %+v (an empty box reports nothing at first)", es)
	}
	if es = border.Poll(); len(es) != 1 || es[0].Width != 250 || es[0].Height != 80 {
		t.Fatalf("first border poll %+v", es)
	}
	if len(content.Poll()) != 0 {
		t.Fatal("a second poll with no change reported")
	}

	// A narrower viewport changes both boxes of the percentage width.
	p.Resize(200, 300, 1)
	if es = content.Poll(); len(es) != 1 || es[0].Width != 100 {
		t.Fatalf("content poll after a resize: %+v", es)
	}
	if es = border.Poll(); len(es) != 1 || es[0].Width != 150 {
		t.Fatalf("border poll after a resize: %+v", es)
	}
}
