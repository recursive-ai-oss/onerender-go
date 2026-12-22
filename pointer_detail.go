package onerender

import "math"

// pointerFinite is v held to [lo, hi]; NaN is the value of a quantity the
// device does not report, 0.
func pointerFinite(v, lo, hi float64) float64 {
	if v != v {
		return 0
	}
	return math.Max(lo, math.Min(hi, v))
}

// pointerSize is a contact width or height: 1 when the host gives none, or
// one that is not a positive finite number (Pointer Events 3, width).
func pointerSize(v float64) float64 {
	if v > 0 && v <= math.MaxFloat64 {
		return v
	}
	return 1
}

// pointerTwist is a clockwise rotation in [0, 359]: an angle outside one turn
// is the same angle within it.
func pointerTwist(v float64) int {
	v = math.Mod(v, 360)
	if v != v {
		return 0
	}
	if v < 0 {
		v += 360
	}
	return int(math.Round(v)) % 360
}

// pointerAngles converts the two tilts, in degrees, to the altitude and
// azimuth angles in radians (Pointer Events 3, converting between tiltX/tiltY
// and altitudeAngle/azimuthAngle). A pen held upright has altitude pi/2.
func pointerAngles(tiltX, tiltY int) (altitude, azimuth float64) {
	x, y := float64(float64(tiltX)*math.Pi)/180, float64(float64(tiltY)*math.Pi)/180
	flat := tiltX == 90 || tiltX == -90 || tiltY == 90 || tiltY == -90
	switch {
	case tiltX == 0:
		if tiltY > 0 {
			azimuth = math.Pi / 2
		} else if tiltY < 0 {
			azimuth = 3 * math.Pi / 2
		}
	case tiltY == 0:
		if tiltX < 0 {
			azimuth = math.Pi
		}
	case !flat:
		azimuth = math.Atan2(math.Tan(y), math.Tan(x))
		if azimuth < 0 {
			azimuth += 2 * math.Pi
		}
	}
	switch {
	case flat:
	case tiltX == 0:
		altitude = math.Pi/2 - math.Abs(y)
	case tiltY == 0:
		altitude = math.Pi/2 - math.Abs(x)
	default:
		tx, ty := math.Tan(x), math.Tan(y)
		altitude = math.Atan(1 / math.Sqrt(float64(tx*tx)+float64(ty*ty)))
	}
	return altitude, azimuth
}

// fillPointer sets the attributes a pointer event has beyond a mouse event's.
func (e *Event) fillPointer(in *PointerInput, pressure float64) {
	// A pointer with no button down presses on nothing, whatever the host
	// last read (observed in browsers).
	if given := pointerFinite(in.Pressure, 0, 1); given > 0 && pressure > 0 {
		pressure = given
	}
	e.Pressure = pressure
	e.TangentialPressure = pointerFinite(in.TangentialPressure, -1, 1)
	e.TiltX = int(math.Round(pointerFinite(in.TiltX, -90, 90)))
	e.TiltY = int(math.Round(pointerFinite(in.TiltY, -90, 90)))
	e.Twist = pointerTwist(in.Twist)
	e.Width, e.Height = pointerSize(in.Width), pointerSize(in.Height)
	e.AltitudeAngle, e.AzimuthAngle = pointerAngles(e.TiltX, e.TiltY)
}

// noContact drops what describes a pointer pressing on the surface, for the
// events of a canceled pointer (Pointer Events 3, pointercancel).
func (e *ptrEvent) noContact() {
	e.pressure, e.in.Pressure, e.in.TangentialPressure = 0, 0, 0
}

// penPointer is the pointerId of the pen in range, which takes one from the
// same series as touch contacts and keeps it until it leaves.
func (st *interaction) penPointer() int {
	if st.penPtr == 0 {
		if st.nextTouchPtr < 2 {
			st.nextTouchPtr = 2
		}
		st.penPtr = st.nextTouchPtr
		st.nextTouchPtr++
	}
	return st.penPtr
}

// boundaryFrom returns the element the pointer events of a mouse or pen were
// last over, before the pointer goes elsewhere. The mouse and the pen are two
// pointers, each with its own over and enter events, and share the one hover
// state and its mouse events (observed in browsers).
func (p *Page) boundaryFrom(id int) NodeID {
	st := p.in()
	if st.hoverPtr == 0 || st.hoverPtr == id {
		st.hoverPtr = id
		return st.hover
	}
	from := NoNode
	if st.otherPtr == id && p.tree.valid(st.otherOver) {
		from = st.otherOver
	}
	st.otherPtr, st.otherOver, st.hoverPtr = st.hoverPtr, st.hover, id
	return from
}

// hoverEvent describes the events the page makes by itself for the pointer
// that is over it, when what is under the pointer changes.
func (st *interaction) hoverEvent() ptrEvent {
	e := ptrEvent{in: PointerInput{X: st.ptrX, Y: st.ptrY}, button: -1, pointer: MousePointerID}
	if st.penPtr != 0 && st.hoverPtr == st.penPtr {
		e.pointer, e.in.PointerType = st.penPtr, PointerPen
	}
	return e
}

// cancelPen ends a pen's press that the window system took away: pointercancel
// at the element that had it, then the pointer is gone (Pointer Events 3,
// pointercancel).
func (p *Page) cancelPen(e ptrEvent) {
	st := p.in()
	t := p.boundaryFrom(e.pointer)
	if ct, ok := p.captureTarget(e.pointer); ok {
		t = ct
	}
	st.buttons, e.buttons = 0, 0
	e.noContact()
	if st.ptrKnown {
		e.in.X, e.in.Y = st.ptrX, st.ptrY
	}
	p.fireMouse("pointercancel", orBody(p, t), e, true, false)
	p.captureEnd(e.pointer, e)
	if t != NoNode {
		p.touchLeave(t, e)
	}
	st.hover, st.downTarget, st.active, st.drag, st.dragRange = NoNode, NoNode, NoNode, NoNode, NoNode
	st.dragCand, st.suppressMouse = dragCandidate{}, false
	st.inPage, st.ptrKnown, st.hoverPtr, st.penPtr = false, false, 0, 0
	if p.sel != nil {
		p.sel.dragging = false
	}
	p.restyleInteraction()
}
