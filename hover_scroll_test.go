package onerender

import (
	"slices"
	"testing"
)

const hoverDoc = `<!doctype html><style>body{margin:0}#s{width:200px;height:100px;overflow:auto}
.b{height:40px}.b:hover{background:#111}</style><div id=s><div class=b id=r0></div><div class=b id=r1></div>
<div class=b id=r2></div><div class=b id=r3></div><div class=b></div><div class=b></div></div>
<div class=b id=p0></div><div class=b id=p1></div><div class=b id=p2></div><div style="height:2000px"></div>`

func hoverLog(p *Page, ids map[string]NodeID) *[]string {
	log := &[]string{}
	for name, id := range ids {
		for _, typ := range []string{"pointerover", "mouseout", "scroll"} {
			p.AddEventListener(id, typ, func(e *Event) {
				if e.Target == id {
					*log = append(*log, e.Type+" "+name)
				}
			}, ListenerOptions{})
		}
	}
	return log
}

func TestHoverFollowsContentScrolledUnderThePointer(t *testing.T) {
	scrolls := map[string]struct {
		run  func(p *Page, s NodeID)
		want []string
	}{
		"wheel":  {func(p *Page, _ NodeID) { p.Wheel(WheelInput{X: 50, Y: 60, DY: 40}) }, []string{"pointerover r2", "mouseout r1", "scroll s"}},
		"script": {func(p *Page, s NodeID) { p.ScrollBy(s, 0, 40) }, []string{"pointerover r2", "mouseout r1", "scroll s"}},
		"key": {func(p *Page, _ NodeID) {
			p.Pointer(PointerInput{Action: PointerDown, X: 50, Y: 60})
			p.Pointer(PointerInput{Action: PointerUp, X: 50, Y: 60})
			p.KeyDown(KeyInput{Key: "ArrowDown"})
		}, []string{"scroll s", "pointerover r2", "mouseout r1"}},
		"animated": {func(p *Page, s NodeID) {
			p.ScrollByWith(s, 0, 40, ScrollOptions{Behavior: ScrollBehaviorSmooth})
			p.Advance(2000)
		}, []string{"pointerover r2", "mouseout r1", "scroll s"}},
	}
	for name, sc := range scrolls {
		p := newTestPage(t, hoverDoc, 400, 300)
		s, r1, r2 := byID(t, p, "s"), byID(t, p, "r1"), byID(t, p, "r2")
		p.Pointer(PointerInput{Action: PointerMove, X: 50, Y: 60})
		p.Frame()
		l := NewDisplayList()
		p.Paint(l, PaintOptions{})
		log := hoverLog(p, map[string]NodeID{"s": s, "r1": r1, "r2": r2})
		sc.run(p, s)
		p.Frame()
		if !p.Hovered(r2) || p.Hovered(r1) || !slices.Equal(*log, sc.want) {
			t.Errorf("%s: hovered r1=%v r2=%v, events %q, want %q", name, p.Hovered(r1), p.Hovered(r2), *log, sc.want)
		}
		p.Paint(l, PaintOptions{})
		fresh := NewDisplayList()
		p.Paint(fresh, PaintOptions{})
		if paintSignature(l) != paintSignature(fresh) {
			t.Errorf("%s: the reused list differs from a fresh one", name)
		}
	}
}

func TestScrollWithoutAPointerSendsNothing(t *testing.T) {
	p := newTestPage(t, hoverDoc, 400, 300)
	s, r1 := byID(t, p, "s"), byID(t, p, "r1")
	p.Pointer(PointerInput{Action: PointerMove, X: 50, Y: 60})
	p.Pointer(PointerInput{Action: PointerLeave})
	log := hoverLog(p, map[string]NodeID{"r1": r1})
	p.ScrollBy(s, 0, 40)
	p.Frame()
	if len(*log) != 0 || p.Hovered(r1) {
		t.Errorf("events %q", *log)
	}
}

// Without hover rules a scroll stays a move of the retained list, pointer or not.
func TestScrollUnderThePointerKeepsTheDamageMove(t *testing.T) {
	doc := `<!doctype html><body style="margin:0"><div id=s style="width:300px;height:200px;overflow:auto;background:#fff">`
	for range 40 {
		doc += `<div style="height:20px;border-bottom:1px solid">row</div>`
	}
	move := func(pointer bool) (DamageMove, bool) {
		p := newTestPage(t, doc, 400, 300)
		if pointer {
			p.Pointer(PointerInput{Action: PointerMove, X: 50, Y: 60})
			p.Frame()
		}
		prev, cur := NewDisplayList(), NewDisplayList()
		p.Paint(prev, PaintOptions{})
		p.Wheel(WheelInput{X: 50, Y: 60, DY: 42})
		p.Frame()
		p.Paint(cur, PaintOptions{})
		var d DamageRegion
		ComputeDamage(prev, cur, &d)
		return d.Move()
	}
	r0, ok0 := move(false)
	r1, ok1 := move(true)
	if !ok0 || !ok1 || r0 != r1 {
		t.Errorf("move without a pointer %v %v, with one %v %v", r0, ok0, r1, ok1)
	}
}

func TestHoverFollowsIntoAndOutOfAFrame(t *testing.T) {
	p := NewPage(Options{Width: 400, Height: 300, Documents: func(string) (string, bool) {
		return `<body style="margin:0"><div id=a style="height:40px">x</div><div id=b style="height:400px">y</div>`, true
	}})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><iframe src=a style="height:100px;width:200px;border:0;display:block"></iframe><div id=under style="height:2000px"></div>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	p.Pointer(PointerInput{Action: PointerMove, X: 20, Y: 20})
	c := p.FrameDocument(p.ElementFromPoint(20, 20))
	a, b := byID(t, c, "a"), byID(t, c, "b")
	c.ScrollBy(c.Tree().Root(), 0, 40)
	p.Frame()
	if !c.Hovered(b) || c.Hovered(a) {
		t.Errorf("after the frame scrolled: a=%v b=%v", c.Hovered(a), c.Hovered(b))
	}
	p.SetScroll(0, 200)
	p.Frame()
	if c.Hovered(b) || !p.Hovered(byID(t, p, "under")) {
		t.Errorf("after the embedder scrolled: frame=%v under=%v", c.Hovered(b), p.Hovered(byID(t, p, "under")))
	}
	p.SetScroll(0, 0)
	p.Frame()
	if !c.Hovered(b) {
		t.Errorf("scrolled back: the frame's content is not hovered")
	}
}
