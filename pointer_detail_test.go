package onerender

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

// pointerLog presses and moves over a box and returns the pointer events the
// page fired at it.
func pointerLog(t *testing.T) (*Page, *[]Event) {
	t.Helper()
	p := dprPage(t, `<!doctype html><body style="margin:0"><div style="width:300px;height:100px;touch-action:none"></div>`, 1)
	log := &[]Event{}
	for _, typ := range []string{EventPointerDown, EventPointerMove, EventPointerUp, EventPointerCancel} {
		p.AddEventListener(NodeWindow, typ, func(e *Event) { *log = append(*log, *e) }, ListenerOptions{})
	}
	return p, log
}

func TestPointerDetailDefaults(t *testing.T) {
	for _, kind := range []PointerType{PointerMouse, PointerPen} {
		p, log := pointerLog(t)
		in := PointerInput{X: 10, Y: 10, PointerType: kind}
		for _, a := range []PointerAction{PointerMove, PointerDown, PointerMove, PointerUp} {
			in.Action = a
			p.Pointer(in)
		}
		if len(*log) == 0 {
			t.Fatal("no events")
		}
		for _, e := range *log {
			want := 0.0
			if e.Buttons != 0 {
				want = 0.5
			}
			if e.Pressure != want {
				t.Errorf("%v %s: pressure %v, want %v", kind, e.Type, e.Pressure, want)
			}
			if e.Width != 1 || e.Height != 1 || e.TiltX != 0 || e.TiltY != 0 || e.Twist != 0 || e.TangentialPressure != 0 || e.AltitudeAngle != math.Pi/2 || e.AzimuthAngle != 0 {
				t.Errorf("%v %s: detail %v %v %v %v %v %v %v %v", kind, e.Type, e.Width, e.Height, e.TiltX, e.TiltY, e.Twist, e.TangentialPressure, e.AltitudeAngle, e.AzimuthAngle)
			}
		}
	}
}

func TestPointerDetailReported(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	for _, c := range []struct {
		in                  PointerInput
		pressure, tangent   float64
		tiltX, tiltY, twist int
		w, h                float64
	}{
		{PointerInput{Pressure: 0.8, TangentialPressure: -0.25, TiltX: 30, TiltY: -20.4, Twist: 45.4, Width: 4, Height: 0.5}, 0.8, -0.25, 30, -20, 45, 4, 0.5},
		{PointerInput{Pressure: 3, TangentialPressure: -7, TiltX: 120, TiltY: -inf, Twist: -1, Width: -2, Height: inf}, 1, -1, 90, -90, 359, 1, 1},
		{PointerInput{Pressure: nan, TangentialPressure: nan, TiltX: nan, TiltY: nan, Twist: nan, Width: nan, Height: nan}, -1, 0, 0, 0, 0, 1, 1},
		{PointerInput{Pressure: -1, Twist: 719.8}, -1, 0, 0, 0, 0, 1, 1},
		{PointerInput{Twist: inf}, -1, 0, 0, 0, 0, 1, 1},
	} {
		for _, kind := range []PointerType{PointerMouse, PointerPen} {
			p, log := pointerLog(t)
			in := c.in
			in.Action, in.X, in.Y, in.PointerType = PointerDown, 10, 10, kind
			p.Pointer(in)
			e := (*log)[len(*log)-1]
			pressure := c.pressure
			if pressure < 0 { // the default of a pressed pointer
				pressure = 0.5
			}
			if e.Type != EventPointerDown || e.Pressure != pressure || e.TangentialPressure != c.tangent || e.TiltX != c.tiltX || e.TiltY != c.tiltY || e.Twist != c.twist || e.Width != c.w || e.Height != c.h {
				t.Errorf("%+v: %s pressure %v tangential %v tilt %v,%v twist %v size %v x %v", c.in, e.Type, e.Pressure, e.TangentialPressure, e.TiltX, e.TiltY, e.Twist, e.Width, e.Height)
			}
			if e.AltitudeAngle != e.AltitudeAngle || e.AzimuthAngle != e.AzimuthAngle {
				t.Errorf("%+v: angles %v %v", c.in, e.AltitudeAngle, e.AzimuthAngle)
			}
		}
	}
}

// The angles of a tilted pen (Pointer Events 3, the conversion).
func TestPointerAngles(t *testing.T) {
	for _, c := range []struct {
		x, y              int
		altitude, azimuth float64
	}{
		{0, 0, math.Pi / 2, 0},
		{45, 0, math.Pi / 4, 0},
		{-45, 0, math.Pi / 4, math.Pi},
		{0, 45, math.Pi / 4, math.Pi / 2},
		{0, -45, math.Pi / 4, 3 * math.Pi / 2},
		{45, 45, math.Atan(1 / math.Sqrt2), math.Pi / 4},
		{-45, -45, math.Atan(1 / math.Sqrt2), 5 * math.Pi / 4},
		{90, 10, 0, 0},
	} {
		a, z := pointerAngles(c.x, c.y)
		if math.Abs(a-c.altitude) > 1e-12 || math.Abs(z-c.azimuth) > 1e-12 {
			t.Errorf("tilt %d,%d: %v %v, want %v %v", c.x, c.y, a, z, c.altitude, c.azimuth)
		}
	}
}

func TestPointerCancelReportsNoPressure(t *testing.T) {
	for _, kind := range []PointerType{PointerTouch, PointerPen} {
		p, log := pointerLog(t)
		p.Pointer(PointerInput{Action: PointerDown, X: 10, Y: 10, PointerType: kind, Pressure: 0.8})
		p.Pointer(PointerInput{Action: PointerCancel, PointerType: kind, Pressure: 0.8, TangentialPressure: 0.3})
		e := (*log)[len(*log)-1]
		if e.Type != EventPointerCancel || e.Pressure != 0 || e.TangentialPressure != 0 {
			t.Errorf("%v: %s pressure %v %v", kind, e.Type, e.Pressure, e.TangentialPressure)
		}
	}
}

// A pen hovers and clicks as a mouse does, under a pointerId of its own, and
// the mouse that follows it has its own over and enter events.
func TestPenIsAHoverPointer(t *testing.T) {
	p := dprPage(t, `<!doctype html><body style="margin:0"><div style="width:300px;height:100px"></div>`, 1)
	var got []string
	for _, typ := range []string{"pointerover", "pointerdown", "pointerup", "pointercancel", "pointerout", "mouseover", "mousedown", "mouseup", "click"} {
		p.AddEventListener(NodeWindow, typ, func(e *Event) { got = append(got, fmt.Sprint(e.Type, " ", e.PointerID)) }, ListenerOptions{})
	}
	for _, in := range []PointerInput{
		{Action: PointerMove, PointerType: PointerPen},
		{Action: PointerDown, PointerType: PointerPen},
		{Action: PointerUp, PointerType: PointerPen},
		{Action: PointerMove},
		{Action: PointerMove, PointerType: PointerPen},
		{Action: PointerDown, PointerType: PointerPen},
		{Action: PointerCancel, PointerType: PointerPen},
		{Action: PointerMove, PointerType: PointerPen},
	} {
		in.X, in.Y = 10, 10
		p.Pointer(in)
	}
	want := []string{
		"pointerover 2", "mouseover 0",
		"pointerdown 2", "mousedown 0", "pointerup 2", "mouseup 0", "click 0",
		"pointerover 1", // the mouse arrives where the hover already is
		"pointerdown 2", "mousedown 0", "pointercancel 2", "pointerout 2",
		"pointerover 3", "mouseover 0", // a canceled pen is gone
	}
	if !slices.Equal(got, want) {
		t.Errorf("events\n%q\nwant\n%q", got, want)
	}
}

// The contacts of a touch report give their pointer events a pressure and a
// size.
func TestTouchContactReachesPointerEvents(t *testing.T) {
	p, log := pointerLog(t)
	big := TouchPoint{ID: 1, X: 10, Y: 10, RadiusX: 10, RadiusY: 6, Force: 0.25}
	p.DispatchTouch(TouchInput{Action: TouchStart, Points: []TouchPoint{big, {ID: 2, X: 40, Y: 10}}})
	big.X, big.Force = 14, 0.75
	p.DispatchTouch(TouchInput{Action: TouchMove, Points: []TouchPoint{big, {ID: 2, X: 40, Y: 10}}})
	// Neither a repeated report nor a turned contact changes a pointer.
	p.DispatchTouch(TouchInput{Action: TouchMove, Points: []TouchPoint{big}})
	big.RotationAngle = 90
	p.DispatchTouch(TouchInput{Action: TouchMove, Points: []TouchPoint{big}})
	p.DispatchTouch(TouchInput{Action: TouchEnd, Points: []TouchPoint{big}})
	p.DispatchTouch(TouchInput{Action: TouchCancel})
	var got []string
	for _, e := range *log {
		got = append(got, fmt.Sprint(e.Type, " ", e.Pressure, " ", e.Width, "x", e.Height))
	}
	want := []string{"pointerdown 0.25 20x12", "pointerdown 1 2x2", "pointermove 0.75 20x12", "pointerup 0 1x1", "pointercancel 0 2x2"}
	if !slices.Equal(got, want) {
		t.Errorf("events\n%q\nwant\n%q", got, want)
	}
}
