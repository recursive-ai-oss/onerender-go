package onerender

// The event types the engine dispatches, spelled as the DOM spells them. They
// are the strings [Page.AddEventListener] matches against [Event.Type]. A
// listener may also be added for a type the engine never dispatches, and
// [Page.DispatchEvent] sends any type a host names.
const (
	// UI Events: mouse. Pointer events carry the same fields.
	EventClick       = "click"
	EventAuxClick    = "auxclick"
	EventDblClick    = "dblclick"
	EventContextMenu = "contextmenu"
	EventMouseDown   = "mousedown"
	EventMouseUp     = "mouseup"
	EventMouseMove   = "mousemove"
	EventMouseOver   = "mouseover"
	EventMouseOut    = "mouseout"
	EventMouseEnter  = "mouseenter"
	EventMouseLeave  = "mouseleave"

	// Pointer Events.
	EventPointerDown   = "pointerdown"
	EventPointerUp     = "pointerup"
	EventPointerMove   = "pointermove"
	EventPointerOver   = "pointerover"
	EventPointerOut    = "pointerout"
	EventPointerEnter  = "pointerenter"
	EventPointerLeave  = "pointerleave"
	EventPointerCancel = "pointercancel"

	// UI Events: wheel, keyboard, focus.
	EventWheel    = "wheel"
	EventKeyDown  = "keydown"
	EventKeyUp    = "keyup"
	EventKeyPress = "keypress"
	EventFocus    = "focus"
	EventBlur     = "blur"
	EventFocusIn  = "focusin"
	EventFocusOut = "focusout"

	// Editing, forms and selection.
	EventBeforeInput     = "beforeinput"
	EventInput           = "input"
	EventChange          = "change"
	EventSelect          = "select"
	EventSelectStart     = "selectstart"
	EventSelectionChange = "selectionchange"
	EventSubmit          = "submit"
	EventReset           = "reset"
	EventInvalid         = "invalid"
	EventCopy            = "copy"
	EventCut             = "cut"
	EventPaste           = "paste"
	EventFormData        = "formdata"

	// Dialogs, popovers and find in page.
	EventCancel       = "cancel"
	EventClose        = "close"
	EventToggle       = "toggle"
	EventBeforeToggle = "beforetoggle"
	EventBeforeMatch  = "beforematch"

	// HTML drag and drop (HTML Standard section 6.11).
	EventDragStart = "dragstart"
	EventDrag      = "drag"
	EventDragEnter = "dragenter"
	EventDragOver  = "dragover"
	EventDragLeave = "dragleave"
	EventDrop      = "drop"
	EventDragEnd   = "dragend"

	EventCompositionStart  = "compositionstart"
	EventCompositionUpdate = "compositionupdate"
	EventCompositionEnd    = "compositionend"

	// Viewport and scrolling.
	EventScroll = "scroll"
	// EventResize fires at the window from the [Page.Frame] that follows a
	// change of the viewport size (see [Page.Resize]).
	EventResize = "resize"
	// EventLoad and EventError say that the picture of an img element or an
	// image input is there, or cannot be had. Neither bubbles nor can be
	// canceled. They fire at [Page.Frame].
	//
	// EventLoad is also the window's load event. A page that loaded a document
	// ([Page.LoadDocument]) fires it once, after the events of the pictures of
	// the same frame, at the first [Page.Frame] at which the document waits for
	// nothing that [Options].Pending reports as late: no style sheet, web font
	// or picture, of nested documents too; with [Options].Scripting set, a
	// picture or frame with loading=lazy is not waited for (without it nothing
	// is lazy). A document that waits for nothing fires it at its
	// first frame. Listeners are added at [NodeWindow] and see [NodeDocument]
	// as the Target. Only paint reads background and border images, so when
	// Pending is set the page asks for those before it fires the event.
	//
	// A host that dispatches its own load event, after running scripts for
	// instance, sets [Options].NoWindowLoad, or its listeners run twice: the
	// page's event is the one with [Event].Trusted set.
	EventLoad  = "load"
	EventError = "error"

	// CSS Transitions and Animations.
	EventTransitionRun      = "transitionrun"
	EventTransitionStart    = "transitionstart"
	EventTransitionEnd      = "transitionend"
	EventTransitionCancel   = "transitioncancel"
	EventAnimationStart     = "animationstart"
	EventAnimationIteration = "animationiteration"
	EventAnimationEnd       = "animationend"
	EventAnimationCancel    = "animationcancel"
)
