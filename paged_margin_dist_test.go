package onerender

import "testing"

// Auto widths of margin boxes share the room by CSS Paged Media 3 section
// 5.3.2.2: past the max-content sizes in proportion to them, between the
// min-content and max-content sizes in proportion to the difference, and
// below the min-content sizes in proportion to those sizes.
func TestDistributeMarginBoxesUsesMinAndMaxContent(t *testing.T) {
	cases := []struct {
		name  string
		total float64
		s     [3]boxSpec
		want  [3]float64
	}{
		{"between min and max", 20, [3]boxSpec{{gen: true, minC: 4, maxC: 17}, {}, {gen: true, minC: 2, maxC: 5}}, [3]float64{15.375, 0, 4.625}},
		{"below min", 20, [3]boxSpec{{gen: true, minC: 18, maxC: 18}, {}, {gen: true, minC: 6, maxC: 6}}, [3]float64{15, 0, 5}},
		{"above max", 20, [3]boxSpec{{gen: true, minC: 2, maxC: 4}, {}, {gen: true, minC: 2, maxC: 8}}, [3]float64{20.0 / 3, 0, 40.0 / 3}},
		{"centre below min", 20, [3]boxSpec{{gen: true, minC: 18, maxC: 27}, {gen: true, minC: 12, maxC: 12}, {gen: true, minC: 6, maxC: 6}}, [3]float64{7.5, 5, 7.5}},
	}
	for _, c := range cases {
		got := distribute(c.total, c.s)
		for i := range got {
			if d := got[i] - c.want[i]; d > 1e-9 || d < -1e-9 {
				t.Errorf("%s: got %v, want %v", c.name, got, c.want)
				break
			}
		}
	}
}

// A background that propagates to the canvas runs across the pages, in a
// vertical mode too, where the root box spans the pages along the page's
// width and includes the room a block pushed to the next page left behind
// (CSS Paged Media 3 section 3.3).
func TestCanvasBoxRunsAcrossPagesInVerticalMode(t *testing.T) {
	for _, mode := range []string{"vertical-lr", "vertical-rl"} {
		_, d := paginate(t, `<style>html{writing-mode:`+mode+`}html,body{margin:0}@page{size:300px 200px;margin:0}</style><div style="width:200px;height:50px;break-inside:avoid"></div><div style="width:300px;height:50px;break-inside:avoid"></div>`, PagedOptions{})
		if len(d.Pages) != 2 {
			t.Fatalf("%s: %d pages, want 2", mode, len(d.Pages))
		}
		for i, pb := range d.Pages {
			if !pb.hasCanvasBox || pb.canvasBox.W != 600 || pb.canvasBox.X != float64(-300*i) {
				t.Errorf("%s page %d: canvas box %v (set %v), want 600 wide starting at %v", mode, i, pb.canvasBox, pb.hasCanvasBox, -300*i)
			}
		}
	}
}
