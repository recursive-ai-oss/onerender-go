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
