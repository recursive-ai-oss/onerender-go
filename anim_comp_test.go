package onerender

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
)

// animPage is a page of absolutely placed boxes with transform and opacity
// animations, a layout animation and a transition.
const animPage = `<style>
body{margin:0}
@keyframes slide{from{transform:translateX(0)}to{transform:translateX(200px)}}
@keyframes fade{from{opacity:1}to{opacity:.2}}
@keyframes spin{from{transform:rotate(0deg)}to{transform:rotate(90deg)}}
@keyframes grow{from{width:100px}to{width:300px}}
@keyframes both{0%{transform:translate(0,0) scale(1);opacity:.9}50%{transform:translate(30px,10px) scale(1.5);opacity:.4}100%{transform:translate(60px,0) scale(1);opacity:1}}
@keyframes ind{from{translate:0 0;rotate:0deg;scale:1}to{translate:40px 10%;rotate:45deg;scale:2 .5}}
.b{position:absolute;width:100px;height:60px}
#a{left:20px;top:20px;background:#c80000;animation:slide 1s linear forwards}
#b{left:20px;top:100px;background:#0000c8;animation:fade 1s linear forwards}
#c{left:20px;top:200px;background:#00a000;animation:spin 1s linear forwards;transform-origin:10px 10px}
#d{left:20px;top:300px;height:40px;background:#a000a0;animation:grow 1s linear forwards}
#e{left:300px;top:20px;background:#00a0a0;animation:both 2s ease-in-out infinite alternate}
#f{left:300px;top:200px;background:#a0a000;animation:ind 1s cubic-bezier(.2,.8,.2,1) 200ms both}
#g{left:300px;top:300px;background:#808080;transition:transform 1s linear,opacity 1s linear}
#g.on{transform:translateX(100px);opacity:.3}
</style><body><div id=a class=b></div><div id=b class=b></div><div id=c class=b></div><div id=d class=b></div><div id=e class=b></div><div id=f class=b></div><div id=g class=b></div></body>`

// listsClose compares two lists item by item, floats within a small bound:
// a patched matrix is computed from numbers where a fresh paint reads the
// text of the computed value.
func listsClose(tb testing.TB, a, b *DisplayList) bool {
	tb.Helper()
	if a.Len() != b.Len() {
		tb.Logf("lengths %d and %d", a.Len(), b.Len())
		return false
	}
	near := func(x, y float64) bool { return math.Abs(x-y) < 2e-3 }
	for i := 0; i < a.Len(); i++ {
		x, y := a.Item(i), b.Item(i)
		ok := x.Kind == y.Kind && x.ID == y.ID && x.Node == y.Node && x.Blend == y.Blend && x.Parent == y.Parent && x.Match == y.Match && near(x.Opacity, y.Opacity)
		for k := 0; k < 6 && ok; k++ {
			ok = near(x.Matrix[k], y.Matrix[k])
		}
		ok = ok && near(x.Rect.X, y.Rect.X) && near(x.Rect.Y, y.Rect.Y) && near(x.Rect.W, y.Rect.W) && near(x.Rect.H, y.Rect.H)
		if !ok {
			tb.Logf("item %d differs:\n  %+v\n  %+v", i, *x, *y)
			return false
		}
	}
	return true
}

func animTestPage(tb testing.TB, src string) *Page {
	tb.Helper()
	return newTestPage(tb, src, 600, 450)
}

// A frame of transform and opacity animation patches the list and does no
// layout.
func TestCompositorPatchesWithoutLayout(t *testing.T) {
	// Only the elements on the compositor path: a layout animation would ask
	// for a repaint.
	src := strings.Replace(animPage, `<div id=d class=b></div>`, ``, 1)
	p := animTestPage(t, src)
	l := paintList(t, p)
	layouts := p.LayoutCount()
	// The first frame of a fade adds the group the element did not have.
	p.SetTime(10)
	if !p.PatchAnimations(l, nil) {
		t.Fatal("the opacity group of the fade appeared without a paint")
	}
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, ms := range []float64{50, 120, 400, 650, 999, 1000, 1500, 2300} {
		p.SetTime(ms)
		if p.PatchAnimations(l, nil) {
			t.Fatalf("t=%v: PatchAnimations asked for a paint", ms)
		}
		fresh := animTestPage(t, src)
		fresh.SetTime(ms)
		if !listsClose(t, l, paintList(t, fresh)) {
			t.Fatalf("t=%v: the patched list differs from a fresh paint", ms)
		}
	}
	if p.LayoutCount() != layouts {
		t.Fatalf("laid out %d times while patching", p.LayoutCount()-layouts)
	}
	// Painting afterwards reads the same state and still lays nothing out.
	if !listsClose(t, l, paintList(t, p)) || p.LayoutCount() != layouts {
		t.Fatalf("a paint after patching differs or laid out (%d)", p.LayoutCount()-layouts)
	}
}

// An animation of a layout property cannot be patched.
func TestCompositorAsksForPaintForLayoutAnimation(t *testing.T) {
	p := animTestPage(t, animPage)
	l := paintList(t, p)
	p.SetTime(300)
	if !p.PatchAnimations(l, nil) {
		t.Fatal("a width animation was patched")
	}
	layouts := p.LayoutCount()
	fresh := animTestPage(t, animPage)
	fresh.SetTime(300)
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if p.LayoutCount() == layouts {
		t.Fatal("the width animation laid nothing out")
	}
	if !listsClose(t, l, paintList(t, fresh)) {
		t.Fatal("the repaint differs from a fresh paint")
	}
}

// A steady-state frame allocates nothing.
func TestCompositorFrameAllocatesNothing(t *testing.T) {
	src := strings.Replace(animPage, `<div id=d class=b></div>`, ``, 1)
	p := animTestPage(t, src)
	l := paintList(t, p)
	p.SetTime(10)
	if p.PatchAnimations(l, nil) {
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	now := 10.0
	allocs := testing.AllocsPerRun(200, func() {
		now += 7
		p.SetTime(now)
		if p.PatchAnimations(l, nil) {
			panic("needs paint")
		}
	})
	if allocs != 0 {
		t.Fatalf("%v allocations per frame", allocs)
	}
}

// A transition started by an edit is on the compositor path from the
// repaint after the edit.
func TestCompositorTransitionAfterEdit(t *testing.T) {
	p := animTestPage(t, animPage)
	doc := p.doc
	g := doc.DocumentElement().LastChild().LastChild()
	ed := doc.Edit()
	if err := ed.SetAttribute(g, "class", "b on"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	l := paintList(t, p)
	layouts := p.LayoutCount()
	p.SetTime(500)
	// #a-#c, #e and #f animate transform and opacity; #d's width needs a paint.
	if !p.PatchAnimations(l, nil) {
		t.Fatal("width animation not reported")
	}
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	g0 := p.LayoutCount()
	p.SetTime(510)
	p.PatchAnimations(l, nil)
	if p.LayoutCount() != g0 {
		t.Fatal("laid out for a patch")
	}
	_ = layouts
	id := byID(t, p, "g")
	var m Matrix
	var op float64
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Node == id {
			switch it.Kind {
			case ItemPushTransform:
				m = it.Matrix
			case ItemPushGroup:
				op = it.Opacity
			}
		}
	}
	if math.Abs(m[4]-51) > 0.01 || math.Abs(op-(1-0.7*0.51)) > 0.001 {
		t.Fatalf("at 510 ms the transition shows translate %v opacity %v", m[4], op)
	}
}

// The patched list equals a full recompute of the same history, over random
// clocks and random edits.
func TestCompositorPatchedEqualsFullRecompute(t *testing.T) {
	seeds := 40
	if testing.Short() {
		seeds = 8
	}
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		a := animTestPage(t, animPage)
		b := animTestPage(t, animPage)
		l := paintList(t, a)
		now := 0.0
		for step := 0; step < 14; step++ {
			now += float64(r.Intn(400))
			if r.Intn(4) == 0 {
				// An edit that changes animation or transition inputs.
				var prop, val string
				switch r.Intn(5) {
				case 0:
					prop, val = "animation-duration", fmt.Sprintf("%dms", 200+r.Intn(1500))
				case 1:
					prop, val = "animation-play-state", []string{"paused", "running"}[r.Intn(2)]
				case 2:
					prop, val = "opacity", fmt.Sprintf("%.2f", r.Float64())
				case 3:
					prop, val = "transform", fmt.Sprintf("rotate(%ddeg)", r.Intn(90))
				default:
					prop, val = "animation-delay", fmt.Sprintf("%dms", r.Intn(300))
				}
				for _, pg := range []*Page{a, b} {
					pg.SetTime(now)
					doc := pg.doc
					kids := []string{"a", "b", "c", "e", "f", "g"}
					k := kids[(seed+step)%len(kids)]
					var el = doc.DocumentElement().LastChild().FirstChild()
					for n := el; n.Valid(); n = n.NextSibling() {
						if n.ID() == k {
							el = n
							break
						}
					}
					ed := doc.Edit()
					if err := ed.SetStyle(el, prop, val, false); err != nil {
						t.Fatal(err)
					}
					cs := ed.Commit()
					if _, err := pg.Update(cs.New, cs); err != nil {
						t.Fatal(err)
					}
				}
				if err := a.Paint(l, PaintOptions{}); err != nil {
					t.Fatal(err)
				}
			} else {
				a.SetTime(now)
				if a.PatchAnimations(l, nil) {
					if err := a.Paint(l, PaintOptions{}); err != nil {
						t.Fatal(err)
					}
				}
				b.SetTime(now)
			}
			if !listsClose(t, l, paintList(t, b)) {
				t.Fatalf("seed %d step %d (t=%v): the patched list differs from a full recompute", seed, step, now)
			}
		}
	}
}
