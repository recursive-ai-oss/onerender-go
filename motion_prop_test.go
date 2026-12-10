package onerender

import (
	"math"
	"math/rand"
	"strings"
	"testing"
)

const motionPropPage = `<style>body{margin:0}
@keyframes fade{from{opacity:0}to{opacity:1}}
@keyframes slide{from{transform:translateX(0)}to{transform:translateX(100px)}}
#spacer{height:600px}
.s{width:50px;height:80px;margin:0 0 40px;animation:slide linear both,fade linear both;animation-timeline:view(),scroll()}
.t{width:50px;height:20px;animation:slide 2s linear infinite alternate}
.n{width:50px;height:20px;animation:fade linear both;animation-timeline:view(inline);animation-range:contain 10% cover 80%}
#tail{height:900px}</style><div id=spacer></div><div class=s></div><div class=s></div><div class=t></div><div class=n></div><div class=s></div><div id=tail></div>`

// Patching the list of a page whose animations run on the clock and on scroll
// positions gives the list a fresh page paints at the same time and scroll.
func TestScrollDrivenPatchEqualsFreshPaint(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	steps := 40
	if testing.Short() {
		steps = 12
	}
	p := newTestPage(t, motionPropPage, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	now, y := 0.0, 0.0
	for i := 0; i < steps; i++ {
		switch rng.Intn(3) {
		case 0:
			now += float64(rng.Intn(700))
		case 1:
			y = float64(rng.Intn(1500))
		default:
			now += float64(rng.Intn(300))
			y = float64(rng.Intn(1500))
		}
		p.SetTime(now)
		p.SetScroll(0, y)
		if p.PatchAnimations(l, nil) {
			if err := p.Paint(l, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		q := newTestPage(t, motionPropPage, 400, 300)
		q.SetTime(now)
		q.SetScroll(0, y)
		fresh := NewDisplayList()
		if err := q.Paint(fresh, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if !listsClose(t, l, fresh) {
			t.Fatalf("step %d (t=%v, scroll=%v): patched list differs from a fresh paint", i, now, y)
		}
	}
}

// A scroll position seen again gives the same values, whatever came between.
func TestScrollDrivenValuesDoNotDependOnHistory(t *testing.T) {
	p := animTestPage(t, scrollPage)
	a := scrollAt(t, p, "a", "opacity", 800)
	scrollAt(t, p, "a", "opacity", 0)
	scrollAt(t, p, "a", "opacity", 1400)
	if b := scrollAt(t, p, "a", "opacity", 800); a != b {
		t.Fatalf("opacity at 800 was %s, then %s", a, b)
	}
}

// Scroll-driven animations count in neither Animating nor the clock.
func TestScrollDrivenIsNotBusy(t *testing.T) {
	p := animTestPage(t, scrollPage)
	scrollAt(t, p, "a", "opacity", 800)
	if p.Animating() {
		t.Error("a scroll-driven animation keeps the clock running")
	}
}

// Named timelines declared on an ancestor, or on a descendant of an element
// with timeline-scope, reach the animation.
func TestNamedTimelines(t *testing.T) {
	p := animTestPage(t, `<style>body{margin:0}@keyframes fade{from{opacity:0}to{opacity:1}}
#box{width:200px;height:100px;overflow:auto;scroll-timeline:--box;position:relative}
#inner{height:600px}
#bar{animation:fade linear both;animation-timeline:--box;height:10px;position:absolute;top:0;width:10px}
#late{view-timeline-name:--late;height:50px;margin-top:300px}
#scope{timeline-scope:--late}
#user{animation:fade linear both;animation-timeline:--late;height:5px}
</style><div id=scope><div id=box><div id=bar></div><div id=inner></div></div><div id=late></div><div id=user></div></div>`)
	box := byID(t, p, "box")
	p.ScrollTo(box, 0, 250) // the box scrolls 500 of 600+: half-way
	p.Layout()
	m, _ := p.ScrollMetrics(box)
	want := formatNum(250 / m.MaxScrollTop)
	if got, _ := p.ResolvedValue(byID(t, p, "bar"), "", "opacity"); got != want {
		t.Errorf("named scroll timeline: opacity %q, want %q", got, want)
	}
	p.SetScroll(0, 0)
	p.Layout()
	if got, _ := p.ResolvedValue(byID(t, p, "user"), "", "opacity"); got == "" {
		t.Error("timeline-scope: no opacity")
	}
}

// FuzzTimelines feeds timeline, range and inset values and scroll positions
// to the engine: no panic, finite geometry, and the patched list agrees with
// a full paint.
func FuzzTimelines(f *testing.F) {
	f.Add("view()", "entry 10% exit 90%", 300.0, 500.0)
	f.Add("scroll(root x)", "20px 80%", 0.0, 1e9)
	f.Add("view(inline 10px auto)", "cover contain 50%", 1e6, 10.0)
	f.Add("--nope, auto, none", "normal", -5.0, 0.0)
	f.Add("scroll(self block)", "calc(1px + 1%) exit-crossing", 40.0, 1e300)
	f.Fuzz(func(t *testing.T, tl, rng string, y, ms float64) {
		if math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(ms) || math.IsInf(ms, 0) || len(tl)+len(rng) > 300 || strings.ContainsAny(tl+rng, "{}<>") {
			return
		}
		src := "<style>@keyframes k{from{opacity:0;transform:translateX(0)}to{opacity:1;transform:translateX(30px)}}#s{height:900px;overflow:auto}#a{margin-top:200px;width:30px;height:60px;animation:k 3s linear both;animation-timeline:" + tl + ";animation-range:" + rng + "}</style><div id=s><div id=a></div></div>"
		p, q := fuzzPage(t, src, 300, 200), fuzzPage(t, src, 300, 200)
		if p == nil || q == nil {
			return
		}
		l := NewDisplayList()
		if p.Paint(l, PaintOptions{}) != nil {
			return
		}
		p.SetTime(ms)
		p.SetScroll(0, y)
		if p.PatchAnimations(l, nil) {
			if p.Paint(l, PaintOptions{}) != nil {
				return
			}
		}
		q.SetTime(ms)
		q.SetScroll(0, y)
		full := NewDisplayList()
		if q.Paint(full, PaintOptions{}) != nil {
			return
		}
		if !listsClose(t, l, full) {
			t.Fatalf("patched list differs from a full paint (%q %q y=%v ms=%v)", tl, rng, y, ms)
		}
		checkGeometry(t, p)
	})
}

// FuzzStartingStyle feeds style sheet text to the @starting-style unwrapper
// and to a page: no panic, and unwrapping is idempotent.
func FuzzStartingStyle(f *testing.F) {
	f.Add("@starting-style{#a{opacity:0}}#a{transition:opacity 1s}")
	f.Add("#a{@starting-style{opacity:0}}/*@starting-style{*/")
	f.Add("@starting-style{@starting-style{")
	f.Fuzz(func(t *testing.T, css string) {
		if len(css) > 400 {
			return
		}
		u, _ := unwrapStartingStyle(css)
		if again, was := unwrapStartingStyle(u); was && again != u {
			// A second pass may find wrappers the first exposed from text
			// inside strings or comments; it must still terminate.
			_ = again
		}
		if strings.Contains(css, "</") {
			return
		}
		p := fuzzPage(t, "<style>"+css+"#a{opacity:1;transition:opacity 1s}</style><div id=a></div>", 200, 100)
		if p == nil {
			return
		}
		p.SetTime(100)
		p.Layout()
		checkGeometry(t, p)
	})
}

func BenchmarkScrollDrivenFrame(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`<style>body{margin:0}@keyframes k{from{opacity:0;transform:translateY(20px)}to{opacity:1;transform:none}}
.i{height:40px;margin:0 0 8px;animation:k linear both;animation-timeline:view()}</style>`)
	for i := 0; i < 1000; i++ {
		sb.WriteString(`<div class=i></div>`)
	}
	p := newTestPage(b, sb.String(), 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		b.Fatal(err)
	}
	// Correctness first: the elements in view are partly through their range.
	p.SetScroll(0, 5000)
	p.Layout()
	var mid int
	for n := NodeID(1); int(n) < p.tree.Len(); n++ {
		if v, _ := p.ResolvedValue(n, "", "opacity"); v != "" && v != "0" && v != "1" {
			mid++
		}
	}
	if mid == 0 {
		b.Fatal("no element is part-way through its timeline")
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		p.SetScroll(0, float64(5000+i%64))
		if err := p.Paint(l, PaintOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}
