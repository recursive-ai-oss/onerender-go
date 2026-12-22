package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onerender"
)

// A copy listener that sets data and cancels the event decides what is
// copied; a paste listener reads the clipboard's formats.
func ExampleDataTransfer_clipboard() {
	page := examplePage(`<body><input id=i value="secret words">`, 300, 60)
	clip := &clipboard{}
	page.SetClipboard(clip)
	id := exampleNode(page, "i")
	page.Focus(id, onerender.FocusOptions{})
	page.AddEventListener(id, onerender.EventCopy, func(e *onerender.Event) {
		e.ClipboardData.SetData("text/plain", "redacted")
		e.PreventDefault()
	}, onerender.ListenerOptions{})
	page.AddEventListener(id, onerender.EventPaste, func(e *onerender.Event) {
		fmt.Println("paste offers", e.ClipboardData.Types())
	}, onerender.ListenerOptions{})
	page.SelectAll()
	page.Copy()
	fmt.Println("clipboard:", clip.s)
	page.Paste()
	st, _ := page.State(id)
	fmt.Println("value:", st.Value)
	// Output:
	// clipboard: redacted
	// paste offers [text/plain]
	// value: redacted
}

// A drag that starts in another application runs through the page's drag
// events; a listener that cancels dragover accepts the drop.
func ExamplePage_BeginExternalDrag() {
	page := examplePage(`<body style="margin:0"><div id=zone style="height:50px">drop here</div>`, 300, 100)
	zone := exampleNode(page, "zone")
	for _, typ := range []string{onerender.EventDragEnter, onerender.EventDragOver} {
		page.AddEventListener(zone, typ, func(e *onerender.Event) { e.PreventDefault() }, onerender.ListenerOptions{})
	}
	page.AddEventListener(zone, onerender.EventDrop, func(e *onerender.Event) {
		fmt.Printf("drop: %q files=%d\n", e.DataTransfer.Data("text/plain"), len(e.DataTransfer.Files()))
		e.PreventDefault()
	}, onerender.ListenerOptions{})

	data := onerender.NewDataTransfer()
	data.SetData("text/plain", "from outside")
	at := onerender.PointerInput{X: 20, Y: 20}
	fmt.Println("operation:", page.BeginExternalDrag(data, at))
	effect, dropped := page.DropExternalDrag(at)
	fmt.Println(effect, dropped)
	// Output:
	// operation: copy
	// drop: "from outside" files=0
	// copy true
}

// The host states the media features; the page restyles in place and tells
// a watch when its answer changes.
func ExamplePage_SetMedia() {
	page := examplePage(`<style>p{color:black}@media (prefers-color-scheme:dark){p{color:white}}</style><body><p id=p>x</p>`, 200, 60)
	watch, _ := page.MatchMedia("(prefers-color-scheme: dark)")
	watch.OnChange(func(m bool) { fmt.Println("dark:", m) })
	fmt.Println(page.Tree().Style(exampleNode(page, "p")).Color)
	page.SetMedia(onerender.MediaFeatures{DarkScheme: true})
	fmt.Println(page.Tree().Style(exampleNode(page, "p")).Color)
	// Output:
	// {0 0 0 1}
	// dark: true
	// {1 1 1 1}
}

// ReportValidity focuses the first invalid control and shows Chrome's message
// in a bubble under it.
func ExamplePage_ReportValidity() {
	page := examplePage(`<body><form id=f><input id=a type=email value="me"><input id=b required></form>`, 300, 100)
	fmt.Println(page.ReportValidity(exampleNode(page, "f")))
	b, _ := page.ValidationBubble()
	fmt.Println(b.Message)
	fmt.Println(page.Focused() == exampleNode(page, "a"))
	// Output:
	// false
	// Please include an '@' in the email address. 'me' is missing an '@'.
	// true
}

// A host draws forced colors mode with its own palette; a title bar marks the
// part of the window the user drags it by.
func ExamplePage_AppRegionAt() {
	page := examplePage(`<body style="margin:0"><style>
#bar{app-region:drag;height:30px}
#close{app-region:no-drag;float:right;width:30px;height:30px}
</style><div id=bar><div id=close></div></div><p id=p style="color:#c00">text</p>`, 300, 100)
	page.SetMedia(onerender.MediaFeatures{
		ForcedColors: true,
		SystemColors: map[string]string{"CanvasText": "#102030"},
	})
	fmt.Println(page.AppRegionAt(10, 10), page.AppRegionAt(290, 10), page.AppRegionAt(10, 60))
	v, _ := page.ResolvedValue(exampleNode(page, "p"), "", "color")
	fmt.Println(v)
	// Output:
	// drag no-drag none
	// rgb(16, 32, 48)
}
