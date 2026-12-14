package onerender

import "testing"

func TestElementFromPointInFrames(t *testing.T) {
	const inner = `<!doctype html><html><body style="margin:0"><button id="ib" style="position:absolute;left:20px;top:30px;width:60px;height:20px">in</button><div id="idv" style="position:absolute;left:100px;top:60px;width:40px;height:40px"></div></body></html>`
	p := newTestPage(t, `<!doctype html><html><body style="margin:0"><iframe id="inner" srcdoc='`+inner+`' style="position:absolute;left:10px;top:20px;width:300px;height:150px;border:2px solid #444"></iframe><button id="ob" style="position:absolute;left:400px;top:30px">out</button></body></html>`, 800, 400)
	frame := byID(t, p, "inner")
	child := p.FrameDocument(frame)
	if child == nil {
		t.Fatal("no nested document")
	}
	check := func(x, y float64, wantPage *Page, wantTag, wantID string) {
		t.Helper()
		pg, id := p.ElementFromPointInFrames(x, y)
		if pg != wantPage || id == NoNode {
			t.Fatalf("(%v,%v): page %p node %v, want page %p", x, y, pg, id, wantPage)
		}
		got, _ := pg.Tree().Attr(id, "id")
		if pg.Tree().Tag(id) != wantTag || got != wantID {
			t.Errorf("(%v,%v): %s#%s, want %s#%s", x, y, pg.Tree().Tag(id), got, wantTag, wantID)
		}
	}
	check(45, 60, child, "button", "ib")
	check(130, 120, child, "div", "idv")
	check(250, 100, child, "html", "")
	check(11, 21, p, "iframe", "inner") // the border belongs to the frame element
	check(410, 40, p, "button", "ob")
	if pg, id := p.ElementFromPointInFrames(-1, 5); pg != nil && id != NoNode {
		t.Errorf("outside the viewport: %v %v", pg, id)
	}
}
