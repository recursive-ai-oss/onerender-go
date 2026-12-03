package onerender

import "testing"

// A frame loop skips work on ChangeNone, so Advance must say so once nothing
// is animating, and must say Patch (not Relayout) while a transform or opacity
// animates.
func TestAdvanceReportsNoneWhenIdleAndPatchForCompositorProperties(t *testing.T) {
	for _, tc := range []struct {
		name, css string
		running   Change
	}{
		{"opacity", `opacity:1;transition:opacity 1s linear} #a:hover{opacity:.5}`, ChangePatch},
		{"transform", `transition:transform 1s linear} #a:hover{transform:translateX(50px)}`, ChangePatch},
		// A colour is not something the compositor patches: the host paints.
		{"background-color", `background:#fff;transition:background-color 1s linear} #a:hover{background:#000}`, ChangeRepaint},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newTestPage(t, `<style>#a{width:100px;height:40px;`+tc.css+`</style><div id=a></div>`, 400, 300)
			p.Layout()
			l := NewDisplayList()
			if err := p.Paint(l, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
			if c := p.Advance(16); c != ChangeNone {
				t.Errorf("idle page: Advance = %v, want none", c)
			}
			p.Pointer(PointerInput{Action: PointerMove, X: 10, Y: 10})
			p.Layout()
			if err := p.Paint(l, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 3; i++ {
				c := p.Advance(100)
				if c != tc.running {
					t.Errorf("frame %d while running: Advance = %v, want %v", i, c, tc.running)
				}
				p.Layout()
				if err := p.Paint(l, PaintOptions{}); err != nil {
					t.Fatal(err)
				}
			}
			p.Advance(2000) // finishes
			p.Layout()
			if err := p.Paint(l, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 3; i++ {
				if c := p.Advance(16); c != ChangeNone {
					t.Errorf("after the transition ended, frame %d: Advance = %v, want none", i, c)
				}
			}
		})
	}
}

// A loop that lays out only when told to still sees the end of an animation.
func TestAdvanceWithoutLayoutBetweenFrames(t *testing.T) {
	p := newTestPage(t, `<style>#a{width:100px;height:40px;opacity:1;transition:opacity 1s linear} #a:hover{opacity:.5}</style><div id=a></div>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	p.Pointer(PointerInput{Action: PointerMove, X: 10, Y: 10})
	var got []Change
	for i := 0; i < 14; i++ {
		c := p.Advance(100)
		got = append(got, c)
		if c >= ChangeRepaint {
			p.Layout()
			if err := p.Paint(l, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
		} else if c == ChangePatch && p.PatchAnimations(l, nil) {
			if err := p.Paint(l, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, c := range got[len(got)-3:] {
		if c != ChangeNone {
			t.Errorf("frames: %v, want none at the end", got)
			break
		}
	}
}
