package onerender

import "testing"

func classicPage(t *testing.T, src string, w, h float64) *Page {
	t.Helper()
	p := NewPage(Options{Width: w, Height: h, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	return p
}

func checkBars(t *testing.T, p *Page, pts []struct {
	name string
	x, y float64
	want bool
}) {
	t.Helper()
	for _, c := range pts {
		if got := p.IsOverScrollbar(c.x, c.y); got != c.want {
			t.Errorf("%s (%v,%v): %v, want %v", c.name, c.x, c.y, got, c.want)
		}
	}
}

// A scroll container with both bars: the vertical bar, the horizontal bar and
// the corner count; the scrollport and the page around the box do not.
func TestIsOverScrollbarContainer(t *testing.T) {
	p := classicPage(t, `<style>body{margin:0}
#s{position:absolute;left:60px;top:40px;width:200px;height:100px;overflow:scroll}
#s div{width:400px;height:400px}</style><div id=s><div></div></div>`, 400, 300)
	// The box spans x 60..260 and y 40..140; bars are 15 px.
	checkBars(t, p, []struct {
		name string
		x, y float64
		want bool
	}{
		{"vertical track", 252, 80, true},
		{"vertical up arrow", 252, 42, true},
		{"horizontal track", 120, 132, true},
		{"corner", 252, 132, true},
		{"scrollport", 120, 80, false},
		{"left of the box", 50, 80, false},
		{"right of the box", 262, 80, false},
		{"outside the viewport", -1, 80, false},
	})
	// Scrolling does not move the bars.
	p.ScrollTo(byID(t, p, "s"), 100, 100)
	checkBars(t, p, []struct {
		name string
		x, y float64
		want bool
	}{{"vertical track after a scroll", 252, 80, true}, {"scrollport after a scroll", 120, 80, false}})
}

// The bars of a rotated container are where they are drawn: the point is
// taken back through the transform.
func TestIsOverScrollbarTransformed(t *testing.T) {
	p := classicPage(t, `<style>body{margin:0}
#s{position:absolute;left:200px;top:40px;width:200px;height:100px;overflow:scroll;
transform-origin:0 0;transform:rotate(90deg)}
#s div{width:400px;height:400px}</style><div id=s><div></div></div>`, 500, 400)
	// A box point (lx, ly) is at (200-ly, 40+lx).
	checkBars(t, p, []struct {
		name string
		x, y float64
		want bool
	}{
		{"vertical bar turned sideways", 180, 232, true},
		{"scrollport", 150, 90, false},
		{"where an unturned bar would be", 392, 80, false},
	})
}

// The viewport's own bars count, and overlay or absent bars do not.
func TestIsOverScrollbarViewport(t *testing.T) {
	page := `<style>body{margin:0}div{height:2000px}</style><div></div>`
	p := classicPage(t, page, 400, 300)
	checkBars(t, p, []struct {
		name string
		x, y float64
		want bool
	}{{"viewport bar", 395, 150, true}, {"page", 200, 150, false}})

	p = NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, page)); err != nil {
		t.Fatal(err)
	}
	if p.IsOverScrollbar(395, 150) {
		t.Error("a page with overlay bars has a bar under the pointer")
	}

	p = classicPage(t, `<style>body{margin:0}#s{width:100px;height:100px;overflow:scroll;scrollbar-width:none}
#s div{height:400px}</style><div id=s><div></div></div>`, 400, 300)
	if p.IsOverScrollbar(95, 50) {
		t.Error("scrollbar-width: none has a bar")
	}
}
