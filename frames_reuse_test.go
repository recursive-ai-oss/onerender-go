package onerender

import "testing"

// A list is painted again only when something moved, and the state of a nested
// document is not the embedding page's: these change the nested document alone.

const reuseFramePage = `<body style="margin:0"><div style="height:20px;background:#c00"></div>` +
	`<iframe id=fr style="display:block;border:0;width:200px;height:100px" srcdoc="<style>body{margin:0}#h{height:20px;background:#00c}#h:hover{background:#0c0}</style>` +
	`<div id=h></div><p id=t style='margin:0'>text</p><iframe style='display:block;border:0;width:100px;height:40px' srcdoc='<body style=margin:0><p>deeper</p><div style=height:300px></div>'></iframe><div style='height:400px;background:#ccc'></div>"></iframe>`

// repainted fails unless painting into l again gives what a new list would
// hold, and that differs from what l held.
func repainted(t *testing.T, p *Page, l *DisplayList, what string) {
	t.Helper()
	stamp := l.stamp
	fresh := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := p.Paint(fresh, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if !listsEqual(t, l, fresh) {
		t.Errorf("%s: the reused list differs from a fresh one", what)
	}
	if l.stamp == stamp {
		t.Errorf("%s: the list was not painted again", what)
	}
}

func TestReusedListFollowsNestedDocument(t *testing.T) {
	p := newTestPage(t, reuseFramePage, 300, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	child := p.FrameDocument(byID(t, p, "fr"))
	var deeper *Page
	for id := NodeID(1); int(id) < child.Tree().Len(); id++ {
		if child.Tree().Tag(id) == "iframe" {
			deeper = child.FrameDocument(id)
		}
	}
	if deeper == nil {
		t.Fatal("no document nested two deep")
	}
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}

	// Nothing changed: the list stands, at no cost.
	stamp := l.stamp
	if n := testing.AllocsPerRun(50, func() {
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Errorf("painting an unchanged page allocates %v times", n)
	}
	if l.stamp != stamp {
		t.Error("an unchanged page was painted again")
	}

	child.ScrollTo(child.Tree().Root(), 0, 30)
	repainted(t, p, l, "a scroll")
	deeper.ScrollTo(deeper.Tree().Root(), 0, 10)
	repainted(t, p, l, "a scroll two deep")
	p.Wheel(WheelInput{X: 150, Y: 60, DY: -20})
	p.Frame()
	repainted(t, p, l, "a wheel")
	child.ScrollTo(child.Tree().Root(), 0, 0)
	repainted(t, p, l, "a scroll back")
	p.Pointer(PointerInput{Action: PointerMove, X: 150, Y: 30})
	repainted(t, p, l, "a hover")
	ed := child.Document().Edit()
	if err := ed.SetInnerHTML(child.DOMNode(byID(t, child, "t")), "other words"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := child.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	repainted(t, p, l, "an edit")
}

func TestReusedListFollowsNestedAnimation(t *testing.T) {
	p := newTestPage(t, `<iframe id=fr style="border:0;width:100px;height:60px" srcdoc="<style>@keyframes c{from{background:#000}to{background:#fff}}div{height:20px;animation:c 1s linear}</style><div></div>"></iframe>`, 200, 200)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, ms := range []float64{250, 500, 2000} {
		p.SetTime(ms)
		p.Frame()
		repainted(t, p, l, "an animation")
	}
}
