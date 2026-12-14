package onerender

import "strings"

// eventInterfaceOf names the DOM interface UI Events gives an event type.
func eventInterfaceOf(typ string) string {
	switch {
	case isPointerEventType(typ):
		return "PointerEvent"
	case typ == "click" || typ == "auxclick" || typ == "contextmenu":
		// Browsers make these PointerEvents; every PointerEvent is a MouseEvent.
		return "PointerEvent"
	case typ == "dblclick" || strings.HasPrefix(typ, "mouse"):
		return "MouseEvent"
	case typ == "wheel":
		return "WheelEvent"
	case typ == "touchstart" || typ == "touchmove" || typ == "touchend" || typ == "touchcancel":
		return "TouchEvent"
	case typ == "keydown" || typ == "keyup" || typ == "keypress":
		return "KeyboardEvent"
	case typ == "focus" || typ == "blur" || typ == "focusin" || typ == "focusout":
		return "FocusEvent"
	case typ == "input" || typ == "beforeinput":
		return "InputEvent"
	case strings.HasPrefix(typ, "composition"):
		return "CompositionEvent"
	case typ == "copy" || typ == "cut" || typ == "paste":
		return "ClipboardEvent"
	case typ == "drag" || typ == "dragstart" || typ == "dragend" || typ == "dragenter" || typ == "dragover" || typ == "dragleave" || typ == "drop":
		return "DragEvent"
	case typ == "submit":
		return "SubmitEvent"
	case typ == "toggle" || typ == "beforetoggle":
		return "ToggleEvent"
	case typ == EventCommand:
		return "CommandEvent"
	case typ == "formdata":
		return "FormDataEvent"
	}
	return "Event"
}

// Interface returns the name of the DOM interface the event implements:
// "PointerEvent", "MouseEvent", "WheelEvent", "KeyboardEvent", "FocusEvent",
// "InputEvent", "TouchEvent", "CompositionEvent", "ClipboardEvent", "DragEvent", "SubmitEvent", "ToggleEvent", "FormDataEvent", "CommandEvent" or plain "Event". It says
// which of the fields of Event are meaningful. An event a host
// builds itself and dispatches is a plain "Event".
func (e *Event) Interface() string {
	if e.iface == "" {
		return "Event"
	}
	return e.iface
}

// PropagationStopped reports whether a listener called StopPropagation or
// StopImmediatePropagation (the DOM's cancelBubble).
func (e *Event) PropagationStopped() bool { return e.stopped }
