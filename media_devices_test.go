package onerender

import "testing"

const devicesPage = `<style>#a{color:red}@media (any-pointer:coarse){#a{color:blue}}
@media (any-pointer:fine){#a{background-color:#0f0}}
@media (any-hover:hover){#a{width:50px}}
#b{width:100px;height:60px;overflow:auto;resize:both;position:absolute;left:10px;top:10px}</style><p id=a>x</p><div id=b>t</div>`

// Media Queries 4 sections 5.3 and 5.4: any-pointer and any-hover describe the
// whole set of devices, so a host with a mouse and a touch screen matches
// both fine and coarse.
func TestInputDevicesAsASet(t *testing.T) {
	cases := []struct {
		name         string
		dev          InputDevices
		coarse, fine bool
		hover        bool
	}{
		{"mouse", DevicesMouse, false, true, true},
		{"touch", DevicesTouch, true, false, false},
		{"both", DevicesMouseAndTouch, true, true, true},
		{"none", InputDevices{}, false, false, false},
	}
	for _, c := range cases {
		p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t), InputDevices: &c.dev})
		if err := p.LoadDocument(parseHTML(t, devicesPage)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		check := func(p *Page, when string) {
			st := p.Tree().Style(byID(t, p, "a"))
			if got := st.Color == (Color{0, 0, 1, 1}); got != c.coarse {
				t.Errorf("%s %s: any-pointer coarse matched %v, want %v", c.name, when, got, c.coarse)
			}
			if got := st.BackgroundColor.A != 0; got != c.fine {
				t.Errorf("%s %s: any-pointer fine matched %v, want %v", c.name, when, got, c.fine)
			}
			if got := rectOf(t, p, "a").W == 50; got != c.hover {
				t.Errorf("%s %s: any-hover matched %v, want %v", c.name, when, got, c.hover)
			}
		}
		check(p, "at creation")
		// The setter reaches the same state as creation, from any other set.
		q := newTestPage(t, devicesPage, 300, 200)
		q.SetInputDevices(DevicesTouch)
		q.SetInputDevices(c.dev)
		q.Layout()
		check(q, "after SetInputDevices")
	}
}

func TestInputDevicesDecideTheResizeHandle(t *testing.T) {
	p := newTestPage(t, devicesPage, 300, 200)
	desktop := dumpList(p)
	p.SetInputDevices(DevicesTouch)
	touch := dumpList(p)
	p.SetInputDevices(DevicesMouseAndTouch)
	both := dumpList(p)
	if desktop == touch {
		t.Error("the touch-only handle looks like the desktop one")
	}
	if desktop != both {
		t.Errorf("a host with a mouse draws the desktop handle:\n%s", firstDiff(desktop, both))
	}
	r := rectOf(t, p, "b")
	x, y := r.X+r.W-4, r.Y+r.H-4
	p.SetInputDevices(DevicesTouch)
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y, PointerType: PointerTouch})
	p.Pointer(PointerInput{Action: PointerMove, X: x + 20, Y: y, PointerType: PointerTouch})
	p.Pointer(PointerInput{Action: PointerUp, X: x + 20, Y: y, PointerType: PointerTouch})
	if g := rectOf(t, p, "b"); g.W != r.W+20 {
		t.Fatalf("a finger drag on a touch-only host gave width %v from %v", g.W, r.W)
	}
}
