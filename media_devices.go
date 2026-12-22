package onerender

// PointerCapabilities is a set of pointing-device kinds.
type PointerCapabilities uint8

// The kinds of pointing device (Media Queries 4 section 5.3).
const (
	// PointerCapFine is a device with pixel accuracy, such as a mouse.
	PointerCapFine PointerCapabilities = 1 << iota
	// PointerCapCoarse is a limited-accuracy device, such as a finger.
	PointerCapCoarse
)

// InputDevices describes every pointing device a host has, for the any-pointer
// and any-hover features (Media Queries 4 sections 5.3 and 5.4): a laptop
// with a touch screen has a fine and a coarse pointer at once. The zero value
// is a host with no pointing device.
type InputDevices struct {
	// Pointers are the kinds of device present.
	Pointers PointerCapabilities
	// AnyHover is whether any device can hover.
	AnyHover bool
}

// The usual host device sets.
var (
	// DevicesMouse is a mouse: a fine pointer that can hover.
	DevicesMouse = InputDevices{Pointers: PointerCapFine, AnyHover: true}
	// DevicesTouch is a touch screen: a coarse pointer that cannot hover.
	DevicesTouch = InputDevices{Pointers: PointerCapCoarse}
	// DevicesMouseAndTouch has both.
	DevicesMouseAndTouch = InputDevices{Pointers: PointerCapFine | PointerCapCoarse, AnyHover: true}
)

// anyPointer is the single any-pointer value that stays in MediaFeatures: the
// most capable member of the set. The cascade and media queries read the whole
// set, so (any-pointer: fine) and (any-pointer: coarse) both match for a host
// with both kinds of device.
func (d InputDevices) anyPointer() PointerKind {
	switch {
	case d.Pointers&PointerCapFine != 0:
		return PointerFine
	case d.Pointers&PointerCapCoarse != 0:
		return PointerCoarse
	}
	return PointerNone
}

// SetInputDevices replaces the host's pointing devices, as [Options.InputDevices]
// gives them at creation. The page restyles in place as [Page.SetMedia] does,
// and keeps its document, focus, scroll positions and form state; an equal set
// changes nothing.
func (p *Page) SetInputDevices(d InputDevices) {
	old := p.opts.mediaOf()
	p.opts.InputDevices = &d
	if p.opts.mediaOf().equal(old) {
		return
	}
	p.mediaChanged()
}
