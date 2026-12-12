package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

const scrollPatchPage = `<style>body{margin:0}
@keyframes fade{from{opacity:.2}to{opacity:1}}
@keyframes slide{from{transform:translateX(0)}to{transform:translateX(60px)}}
.v{width:50px;height:60px;margin:0 0 30px;background:#468;animation:slide linear both,fade linear both;animation-timeline:view()}
#box{width:200px;height:160px;overflow:hidden;position:relative;background:#eee;border:2px solid #333;margin:10px}
#box p{height:40px;margin:0 0 10px;background:#a63}
#abs{position:absolute;left:30px;top:200px;width:40px;height:40px;background:#3a6}
#bar{width:120px;height:90px;overflow:scroll;background:#cde}
#bar div{height:300px;width:300px;background:linear-gradient(#fff,#888)}
#fx{position:fixed;right:4px;top:4px;width:30px;height:30px;background:#c00}
.t{width:30px;height:30px;background:#06c;transform:rotate(5deg);opacity:.8}
</style><div id=fx></div><div id=box><p></p><p></p><p></p><p></p><p></p><p></p><p></p><p></p><div id=abs></div></div>
<div id=bar><div></div></div>
` + `<div class=t></div><div class=v></div><div class=v></div><div class=v></div><div class=v></div><div class=v></div><div class=v></div><div class=v></div><div style="height:1200px"></div>`

// Patching a list painted for scroll patching follows the scrolls of the
// viewport and of a container exactly as a fresh paint at those offsets, and
// does so without a paint when nothing in the container refuses it.
func TestScrollPatchEqualsFreshPaint(t *testing.T) {
	steps := 60
	if testing.Short() {
		steps = 20
	}
	opts := PaintOptions{ScrollPatch: true}
	rng := rand.New(rand.NewSource(7))
	p := newTestPage(t, scrollPatchPage, 500, 400)
	box, bar := byID(t, p, "box"), byID(t, p, "bar")
	l := NewDisplayList()
	if err := p.Paint(l, opts); err != nil {
		t.Fatal(err)
	}
	patched, painted := 0, 0
	var now, y, by, barY float64
	for i := 0; i < steps; i++ {
		switch rng.Intn(4) {
		case 0:
			y = float64(rng.Intn(900)) + float64(rng.Intn(4))*0.25
		case 1:
			by = float64(rng.Intn(400))
		case 2:
			barY = float64(rng.Intn(300))
		default:
			now += float64(rng.Intn(500))
		}
		p.SetTime(now)
		p.SetScroll(0, y)
		p.ScrollTo(box, 0, by)
		p.ScrollTo(bar, 0, barY)
		if p.PatchAnimations(l, nil) {
			painted++
			if err := p.Paint(l, opts); err != nil {
				t.Fatal(err)
			}
		} else {
			patched++
		}
		q := newTestPage(t, scrollPatchPage, 500, 400)
		q.SetTime(now)
		q.SetScroll(0, y)
		q.ScrollTo(byID(t, q, "box"), 0, by)
		q.ScrollTo(byID(t, q, "bar"), 0, barY)
		fresh := NewDisplayList()
		if err := q.Paint(fresh, opts); err != nil {
			t.Fatal(err)
		}
		if !listsClose(t, l, fresh) {
			t.Fatalf("step %d (t=%v scroll=%v box=%v bar=%v): patched list differs from a fresh paint", i, now, y, by, barY)
		}
	}
	t.Logf("%d steps patched in place, %d painted", patched, painted)
	if patched == 0 {
		t.Fatal("no step was patched")
	}
}

// A container that shows a scrollbar, and a sticky box, make a scroll ask for
// a paint; plain content does not.
func TestScrollPatchRefusals(t *testing.T) {
	opts := PaintOptions{ScrollPatch: true}
	cases := []struct {
		name, html string
		want       bool // PatchAnimations asks for a paint
	}{
		{"plain", `<style>body{margin:0}</style><div style="height:2000px;background:#ccc"></div>`, false},
		{"sticky", `<style>body{margin:0}#s{position:sticky;top:0;height:20px;background:red}</style><div id=s></div><div style="height:2000px"></div>`, true},
		{"local background", `<style>body{margin:0}#b{height:100px;overflow:auto;background:url(data:image/gif;base64,R0lGODlhAQABAAAAACw=) local}</style><div id=b><div style="height:900px"></div></div>`, true},
		{"fixed background", `<style>body{margin:0;background:#fff url(data:image/gif;base64,R0lGODlhAQABAAAAACw=) fixed}</style><div style="height:2000px"></div>`, true},
	}
	for _, c := range cases {
		p := newTestPage(t, c.html, 300, 200)
		l := NewDisplayList()
		if err := p.Paint(l, opts); err != nil {
			t.Fatal(err)
		}
		p.SetScroll(0, 120)
		p.ScrollTo(byIDNoFail(p, "b"), 0, 50)
		p.SetTime(1)
		if got := p.PatchAnimations(l, nil); got != c.want {
			t.Errorf("%s: needPaint = %v, want %v", c.name, got, c.want)
		}
	}
}

// A container whose scrollbar shows is painted again when it scrolls, because
// the thumb moves; the same page with hidden bars is patched.
func TestScrollPatchScrollbarThumb(t *testing.T) {
	const src = `<style>body{margin:0}#b{width:100px;height:100px;overflow:auto}</style><div id=b><div style="height:900px"></div></div>`
	for _, mode := range []ScrollbarMode{ScrollbarsHidden, ScrollbarsClassic} {
		p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t), Scrollbars: mode})
		if err := p.LoadDocument(parseHTML(t, src)); err != nil {
			t.Fatal(err)
		}
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{ScrollPatch: true}); err != nil {
			t.Fatal(err)
		}
		p.ScrollTo(byID(t, p, "b"), 0, 200)
		if got, want := p.PatchAnimations(l, nil), mode == ScrollbarsClassic; got != want {
			t.Errorf("mode %v: needPaint = %v, want %v", mode, got, want)
		}
	}
}

// A scroll changes no layout and no allocation is made patching it.
func TestScrollPatchNoLayout(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<style>body{margin:0}.i{height:40px;margin:0 0 8px;background:#789}</style>`)
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&sb, `<div class=i>%d</div>`, i)
	}
	p := newTestPage(t, sb.String(), 400, 300)
	l := NewDisplayList()
	opts := PaintOptions{ScrollPatch: true}
	if err := p.Paint(l, opts); err != nil {
		t.Fatal(err)
	}
	layouts := p.LayoutCount()
	// A scroll inside the margin that far content was left out beyond (a page
	// of the viewport) is a matrix change.
	p.SetScroll(0, 250)
	if p.PatchAnimations(l, nil) {
		t.Fatal("a plain scroll asked for a paint")
	}
	if p.LayoutCount() != layouts {
		t.Fatal("the scroll laid out")
	}
	// Past it the list needs content it left out, so it is painted again.
	p.SetScroll(0, 700)
	if !p.PatchAnimations(l, nil) {
		t.Fatal("a scroll past the margin of the culled content did not ask for a paint")
	}
	if p.LayoutCount() != layouts {
		t.Fatal("the scroll laid out")
	}
}

// One scrolled frame of 1,000 view-timeline elements: the scroll moves, the
// animated items and the scroll scope are patched, nothing is painted again.
func BenchmarkScrollPatchFrame1000(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`<style>body{margin:0}@keyframes k{from{opacity:0;transform:translateY(20px)}to{opacity:1;transform:translateY(0)}}
.i{height:40px;margin:0 0 8px;background:#789;animation:k linear both;animation-timeline:view()}</style>`)
	for i := 0; i < 1000; i++ {
		sb.WriteString(`<div class=i></div>`)
	}
	src := sb.String()
	opts := PaintOptions{ScrollPatch: true}
	p := newTestPage(b, src, 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, opts); err != nil {
		b.Fatal(err)
	}
	// Correctness first: a patched frame equals a fresh paint.
	p.SetScroll(0, 5003)
	p.SetTime(16)
	if p.PatchAnimations(l, nil) {
		b.Fatal("a scrolled frame asked for a paint")
	}
	q := newTestPage(b, src, 800, 600)
	q.SetScroll(0, 5003)
	q.SetTime(16)
	fresh := NewDisplayList()
	if err := q.Paint(fresh, opts); err != nil {
		b.Fatal(err)
	}
	if !listsClose(b, l, fresh) {
		b.Fatal("the patched list differs from a fresh paint")
	}
	layouts := p.LayoutCount()
	var d DamageRegion
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		p.SetScroll(0, float64(5000+i%64))
		p.SetTime(float64(16 * i))
		if p.PatchAnimations(l, &d) {
			b.Fatal("a scrolled frame asked for a paint")
		}
	}
	if p.LayoutCount() != layouts {
		b.Fatal("a frame laid out")
	}
}
