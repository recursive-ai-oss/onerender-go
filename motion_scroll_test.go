package onerender

import "testing"

const scrollPage = `<style>body{margin:0}
@keyframes fade{from{opacity:0}to{opacity:1}}
#spacer{height:1000px}
#a{height:100px;background:red;animation:fade linear both;animation-timeline:view()}
#b{height:100px;position:fixed;top:0;left:0;width:10px;animation:fade linear both;animation-timeline:scroll()}
#c{height:100px;animation:fade linear both;animation-timeline:view();animation-range:entry 0% entry 100%}
#d{height:1500px}</style><div id=spacer></div><div id=a></div><div id=c></div><div id=b></div><div id=d></div>`

func scrollAt(tb testing.TB, p *Page, id, prop string, y float64) string {
	tb.Helper()
	p.SetScroll(0, y)
	p.Layout()
	v, _ := p.ResolvedValue(byID(tb, p, id), "", prop)
	return v
}

// A view timeline runs from the subject's first edge entering the scrollport
// to its last edge leaving (Scroll-driven Animations 1 section 3.2).
func TestViewTimelineProgress(t *testing.T) {
	p := animTestPage(t, scrollPage)
	// #a spans 1000..1100; the scrollport is 450 tall: cover runs from
	// scroll 550 to scroll 1100.
	for _, c := range []struct {
		y    float64
		want string
	}{{0, "0"}, {550, "0"}, {825, "0.5"}, {1100, "1"}} {
		if got := scrollAt(t, p, "a", "opacity", c.y); got != c.want {
			t.Errorf("scroll %v: opacity = %q, want %q", c.y, got, c.want)
		}
	}
	// #c spans 1100..1200: entry runs from scroll 650 to scroll 750.
	for _, c := range []struct {
		y    float64
		want string
	}{{650, "0"}, {700, "0.5"}, {750, "1"}, {900, "1"}} {
		if got := scrollAt(t, p, "c", "opacity", c.y); got != c.want {
			t.Errorf("scroll %v: entry opacity = %q, want %q", c.y, got, c.want)
		}
	}
}

// A scroll timeline spans the scrollable distance.
func TestScrollTimelineProgress(t *testing.T) {
	p := animTestPage(t, scrollPage)
	p.Layout()
	m, _ := p.ScrollMetrics(p.tree.root)
	max := m.MaxScrollTop
	if max <= 0 {
		t.Fatal("page does not scroll")
	}
	for _, f := range []float64{0, 0.25, 0.5, 1} {
		got := scrollAt(t, p, "b", "opacity", f*max)
		want := formatNum(f)
		if got != want {
			t.Errorf("scroll %v/%v: opacity = %q, want %q", f*max, max, got, want)
		}
	}
}

// An animation on a scroll timeline that is set running again keeps the
// value it was paused at until the next frame (observed in Chrome).
func TestScrollAnimationResumesAtNextFrame(t *testing.T) {
	p := animTestPage(t, `<style>body{margin:0;height:3000px}@keyframes grow{from{width:0}to{width:200px}}
#bar{position:fixed;top:0;left:0;height:20px;width:100px;animation:grow linear both;animation-timeline:scroll()}</style><div id=bar></div>`)
	if got := scrollAt(t, p, "bar", "width", 1275); got != "100px" {
		t.Fatalf("half way: width = %q, want 100px", got)
	}
	motionSetStyle(t, p, "bar", "animation-play-state: paused")
	if got := scrollAt(t, p, "bar", "width", 2550); got != "100px" {
		t.Fatalf("paused: width = %q, want 100px", got)
	}
	motionSetStyle(t, p, "bar", "")
	p.Layout()
	if v, _ := p.ResolvedValue(byID(t, p, "bar"), "", "width"); v != "100px" {
		t.Errorf("set running: width = %q before the next frame, want 100px", v)
	}
	p.Frame()
	if v, _ := p.ResolvedValue(byID(t, p, "bar"), "", "width"); v != "200px" {
		t.Errorf("next frame: width = %q, want 200px", v)
	}
}

// motionSetStyle replaces the style attribute of the element with the given id.
func motionSetStyle(tb testing.TB, p *Page, id, css string) {
	tb.Helper()
	motionSetAttr(tb, p, id, "style", css)
}

// The elapsed time of a scroll-driven animation's events counts the scrolled
// distance of its range at 62,500 px per second (observed in Chrome).
func TestScrollAnimationEventElapsedTime(t *testing.T) {
	p := animTestPage(t, `<style>body{margin:0;height:3000px}@keyframes grow{from{width:0}to{width:200px}}
#bar{position:fixed;top:0;left:0;height:20px;width:100px;animation:grow linear none;animation-timeline:scroll();animation-range:25% 75%}</style><div id=bar></div>`)
	m := watchMotion(p)
	scrollAt(t, p, "bar", "width", 1000)
	p.Frame()
	m.take()
	scrollAt(t, p, "bar", "width", 2550)
	p.Frame()
	// The range is 25% to 75% of 2550 px.
	if got, want := m.take(), "animationend grow @0.0204"; got != want {
		t.Errorf("events = %q, want %q", got, want)
	}
}

// An element that its own scroll timeline shrinks to nothing stops being a
// scroller, and its animation stays where it was (observed in Chrome).
func TestScrollTimelineOfShrunkenScroller(t *testing.T) {
	for _, tl := range []string{"scroll(self)", "--me"} {
		p := animTestPage(t, `<style>body{margin:0}#s{width:300px;height:200px;overflow:auto;scroll-timeline:--me;animation:grow linear both;animation-timeline:`+tl+`}
#in{height:1000px}@keyframes grow{from{width:0}to{width:200px}}</style><div id=s><div id=in></div></div>`)
		for _, y := range []float64{-1, 0, 100, 400, 800} {
			if y >= 0 {
				p.ScrollTo(byID(t, p, "s"), 0, y)
			}
			p.Layout()
			if v, _ := p.ResolvedValue(byID(t, p, "s"), "", "width"); v != "0px" {
				t.Errorf("%s, scrolled to %v: width = %q, want 0px", tl, y, v)
			}
		}
	}
}
