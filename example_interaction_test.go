package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// scrollPage loads a page with a 100px-tall scroll box holding 400px of
// content, and returns the page and the ids of the box and a marker inside it.
func scrollPage(w, h float64) (*onerender.Page, map[string]onerender.NodeID) {
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0">
<div id=box style="width:200px;height:100px;overflow:auto;position:relative;border:2px solid;cursor:pointer">
<div style="height:300px"></div><div id=mark style="height:50px"></div></div>
<a id=link href="#x" style="display:block;height:30px">link</a>`))
	page := onerender.NewPage(onerender.Options{Width: w, Height: h})
	_ = page.LoadDocument(doc)
	page.Layout()
	ids := map[string]onerender.NodeID{}
	for n := range doc.Root().Descendants() {
		if v, ok := n.Get("id"); ok {
			ids[v] = page.NodeOf(n)
		}
	}
	return page, ids
}

// A wheel turn dispatches a wheel event and scrolls the scroller under the
// pointer; pages scroll by lines or pages as well as pixels.
func ExamplePage_Wheel() {
	page, ids := scrollPage(400, 300)
	page.Wheel(onerender.WheelInput{X: 50, Y: 50, DY: 30})
	_, y := page.ScrollOffset(ids["box"])
	fmt.Println("after 30px:", y)
	page.Wheel(onerender.WheelInput{X: 50, Y: 50, DY: 1, Mode: onerender.WheelLine})
	_, y = page.ScrollOffset(ids["box"])
	fmt.Println("after one more line:", y)
	// Output:
	// after 30px: 30
	// after one more line: 70
}

// Frame dispatches the scroll events that scrolling queued.
func ExamplePage_Frame() {
	page, ids := scrollPage(400, 300)
	page.AddEventListener(ids["box"], "scroll", func(e *onerender.Event) {
		fmt.Println("scroll event, bubbles:", e.Bubbles)
	}, onerender.ListenerOptions{})
	page.Wheel(onerender.WheelInput{X: 50, Y: 50, DY: 10})
	page.Wheel(onerender.WheelInput{X: 50, Y: 50, DY: 10})
	fmt.Println("before the frame")
	page.Frame()
	page.Frame() // nothing changed since: no second event
	// Output:
	// before the frame
	// scroll event, bubbles: false
}

// ScrollIntoView scrolls every scroller between the element and the
// viewport.
func ExamplePage_ScrollIntoView() {
	page, ids := scrollPage(400, 300)
	page.ScrollIntoView(ids["mark"])
	_, y := page.ScrollOffset(ids["box"])
	fmt.Println(y)
	// Output: 250
}

// ElementMetrics answers the CSSOM View questions offsetWidth, clientHeight
// and scrollHeight ask.
func ExamplePage_ElementMetrics() {
	page, ids := scrollPage(400, 300)
	m, _ := page.ElementMetrics(ids["box"])
	fmt.Println("offset", m.OffsetWidth, m.OffsetHeight, "client", m.ClientWidth, m.ClientHeight, "border", m.ClientLeft, "scroll", m.ScrollWidth, m.ScrollHeight)
	// Output: offset 204 104 client 200 100 border 2 scroll 200 350
}

// CursorAt resolves the cursor property under a point, with the user-agent
// style sheet's pointer over links.
func ExamplePage_CursorAt() {
	page, _ := scrollPage(400, 300)
	for _, pt := range [][2]float64{{50, 50}, {10, 110}, {399, 299}} {
		c, ok := page.CursorAt(pt[0], pt[1])
		fmt.Println(c.Kind, ok)
	}
	// Output:
	// pointer true
	// pointer true
	// auto true
}

// Pointer input produces the DOM event order of a browser: pointer events,
// then the compatibility mouse events, then click.
func ExamplePage_Pointer() {
	page, ids := scrollPage(400, 300)
	for _, typ := range []string{"pointerdown", "mousedown", "pointerup", "mouseup", "click"} {
		page.AddEventListener(ids["link"], typ, func(e *onerender.Event) {
			fmt.Println(e.Type, e.Interface())
		}, onerender.ListenerOptions{})
	}
	page.Pointer(onerender.PointerInput{Action: onerender.PointerMove, X: 20, Y: 110})
	page.Pointer(onerender.PointerInput{Action: onerender.PointerDown, X: 20, Y: 110})
	page.Pointer(onerender.PointerInput{Action: onerender.PointerUp, X: 20, Y: 110})
	// Output:
	// pointerdown PointerEvent
	// mousedown MouseEvent
	// pointerup PointerEvent
	// mouseup MouseEvent
	// click PointerEvent
}

// The arrow keys scroll the viewport by the configured line distance.
func ExamplePage_SetInputOptions() {
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0"><div style="height:2000px"></div>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300})
	_ = page.LoadDocument(doc)
	page.Layout()
	page.SetInputOptions(onerender.InputOptions{LineScrollPixels: 25})
	page.KeyDown(onerender.KeyInput{Key: "ArrowDown", Code: "ArrowDown"})
	page.KeyUp(onerender.KeyInput{Key: "ArrowDown", Code: "ArrowDown"})
	_, y := page.ScrollOffset(page.Tree().Root())
	fmt.Println(y)
	// Output: 25
}

// Resize changes the viewport and the device pixel ratio, restyling for the
// new media features.
func ExamplePage_Resize() {
	doc, _ := onehtml.ParseBytes([]byte(`<style>#a{width:100px}@media (min-width:500px){#a{width:200px}}</style><body style="margin:0"><div id=a style="height:10px"></div>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300})
	_ = page.LoadDocument(doc)
	page.Layout()
	var a onerender.NodeID
	for n := range doc.Root().Descendants() {
		if v, _ := n.Get("id"); v == "a" {
			a = page.NodeOf(n)
		}
	}
	page.AddEventListener(onerender.NodeWindow, onerender.EventResize, func(e *onerender.Event) {
		fmt.Println(e.Type)
	}, onerender.ListenerOptions{})
	r, _ := page.BoundingClientRect(a)
	fmt.Println(r.W)
	page.Resize(600, 300, 2)
	page.Frame() // the resize event comes with the frame
	r, _ = page.BoundingClientRect(a)
	fmt.Println(r.W, page.DevicePixelRatio())
	// Output:
	// 100
	// resize
	// 200 2
}

// A host that reports a typed letter as a key event and then a separate text
// event marks the key with TextFollows: the key tells the page about the
// press, and the text edits the field.
func ExampleKeyInput_textFollows() {
	doc, _ := onehtml.ParseBytes([]byte(`<body><input id=f>`))
	page := onerender.NewPage(onerender.Options{Width: 300, Height: 100})
	_ = page.LoadDocument(doc)
	page.Layout()
	var f onerender.NodeID
	for n := range doc.Root().Descendants() {
		if v, _ := n.Get("id"); v == "f" {
			f = page.NodeOf(n)
		}
	}
	page.Focus(f, onerender.FocusOptions{})
	for _, typ := range []string{"keydown", "keypress", "beforeinput", "input"} {
		page.AddEventListener(f, typ, func(e *onerender.Event) {
			fmt.Println(e.Type, e.IsComposing)
		}, onerender.ListenerOptions{})
	}
	page.KeyDown(onerender.KeyInput{Key: "a", TextFollows: true})
	page.InsertText("a")
	st, _ := page.State(f)
	fmt.Println(st.Value)
	// Output:
	// keydown false
	// keypress false
	// beforeinput false
	// input false
	// a
}

// A pen's pressure and tilt reach the pointer events.
func ExamplePointerInput_pen() {
	page, ids := scrollPage(400, 300)
	page.AddEventListener(ids["link"], "pointerdown", func(e *onerender.Event) {
		fmt.Printf("%s pressure %v tilt %d,%d twist %d altitude %.2f\n", e.PointerType, e.Pressure, e.TiltX, e.TiltY, e.Twist, e.AltitudeAngle)
	}, onerender.ListenerOptions{})
	page.Pointer(onerender.PointerInput{Action: onerender.PointerDown, X: 20, Y: 110, PointerType: onerender.PointerPen, Pressure: 0.8, TiltX: 45, Twist: 90})
	// Output:
	// pen pressure 0.8 tilt 45,0 twist 90 altitude 0.79
}
