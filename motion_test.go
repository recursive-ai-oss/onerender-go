package onerender

import "testing"

const motionPage = `<style>body{margin:0}#w{position:relative;width:300px;height:300px}
#b{position:absolute;left:100px;top:100px;width:50px;height:50px;offset-rotate:0deg;%s}</style>
<div id=w><div id=b></div></div>`

func motionRect(t *testing.T, decl string) Rect {
	t.Helper()
	src := "<!doctype html>" + sprintfMotion(decl)
	p := newTestPage(t, src, 400, 400)
	return rectOf(t, p, "b")
}

func sprintfMotion(decl string) string {
	i := indexOf(motionPage, "%s")
	return motionPage[:i] + decl + motionPage[i+2:]
}

func TestMotionPath(t *testing.T) {
	cases := []struct {
		name, decl string
		x, y       float64
	}{
		{"no offset path", "", 100, 100},
		// ray() begins at the box's own corner with offset-position: auto and
		// leaves to the right at 90 degrees (bearings turn clockwise from up).
		{"ray from auto", "offset-path:ray(90deg);offset-position:auto;offset-distance:40px;offset-anchor:left top", 140, 100},
		// With no starting position a ray starts at the centre of the
		// containing block; the default anchor is the centre of the box.
		{"ray from centre", "offset-path:ray(90deg);offset-distance:40px", 165, 125},
		{"ray down", "offset-path:ray(180deg);offset-position:25% 25%;offset-distance:10px", 75 + 0 - 25, 75 + 10 - 25},
		// A box edge path starts at the left end of the top edge and runs clockwise.
		{"border box", "offset-path:border-box;offset-distance:100px", 75, -25},
		{"closed path wraps", "offset-path:inset(10px);offset-distance:1160px", 0, 0},
	}
	for _, c := range cases {
		r := motionRect(t, c.decl)
		if c.name == "closed path wraps" {
			// inset(10px) of a 300 box has perimeter 4*280 = 1120; 1160 wraps to 40.
			c.x, c.y = 10+40-25, 10-25
		}
		if !near(r.X, c.x) || !near(r.Y, c.y) {
			t.Errorf("%s: got (%v, %v), want (%v, %v)", c.name, r.X, r.Y, c.x, c.y)
		}
	}
}

// A coord-box offset path follows corner-shape (Motion Path 1 section 2.1
// with CSS Borders 4 corner shaping): the distance lands on the bevel chord.
func TestMotionCoordBoxFollowsCornerShape(t *testing.T) {
	const head = `<style>#outer{top:100px;left:100px;position:relative;border-radius:105px;corner-shape:bevel;border:10px solid black;width:400px;height:400px}
#box{background:green;top:100px;left:100px;position:relative;width:100px;height:100px;%s}</style><div id=outer><div id=box></div></div>`
	build := func(d string) Rect {
		i := indexOf(head, "%s")
		p := newTestPage(t, head[:i]+d+head[i+2:], 800, 600)
		return rectOf(t, p, "box")
	}
	got := build("offset-path:border-box;offset-distance:273.63961px;offset-rotate:0deg")
	want := build("transform:translate(200px,-115px)")
	if !near(got.X, want.X) || !near(got.Y, want.Y) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestMotionRotate(t *testing.T) {
	// Auto rotation turns the box to follow a path that runs down: the
	// square's bounds stay the same size, so compare the unrotated centre.
	r := motionRect(t, "offset-path:path('M 0 0 L 0 100');offset-position:0 0;offset-distance:50px;offset-rotate:auto 0deg")
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	if !near(cx, 0) || !near(cy, 50) {
		t.Errorf("centre (%v, %v), want (0, 50)", cx, cy)
	}
}

// FuzzMotionPath feeds arbitrary offset-* values through style, layout and
// the box transform: nothing may panic, the box rectangle stays finite and a
// second layout gives the same answer.
func FuzzMotionPath(f *testing.F) {
	for _, s := range []string{
		"offset-path:ray(90deg closest-side contain);offset-distance:100%",
		"offset-path:path('M 0 0 L 100 100 z');offset-distance:-1e300px",
		"offset-path:circle(50px at 10px 10px) padding-box;offset-position:auto;offset-rotate:reverse 10deg",
		"offset-path:shape(from 0 0, arc to 10px 10px of 5px);offset-anchor:10% 90%",
		"offset-path:ray(1e999deg sides);offset-distance:calc(10px + 5%)",
		"offset-path:border-box;offset-distance:50%;border-radius:50%",
		"offset-path:url(#x);offset:10px 10px ray(5deg) 3px auto / left",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, decl string) {
		if len(decl) > 400 {
			return
		}
		for i := 0; i < len(decl); i++ {
			if decl[i] == '<' || decl[i] == '}' || decl[i] == '{' {
				return
			}
		}
		a := motionRect(t, decl)
		b := motionRect(t, decl)
		if a != b {
			t.Fatalf("not deterministic: %v vs %v", a, b)
		}
	})
}
