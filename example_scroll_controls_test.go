package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// ScrollControls lists the buttons, marker group and markers of a scroll
// container the way an accessibility tree wants them, and PerformScrollControl
// presses one.
func ExamplePage_ScrollControls() {
	doc, _ := onehtml.ParseBytes([]byte(`<html><head><style>
#s{overflow:auto;height:100px;width:200px;scroll-marker-group:before}
#s::scroll-button(block-end){content:"Down"}
#s::scroll-marker-group{display:flex;height:14px}
#s div{height:80px}
#s div::scroll-marker{content:"dot";display:block}
</style></head><body style="margin:0"><div id=s><div></div><div></div><div></div></div></body></html>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300, Fonts: exampleFonts()})
	_ = page.LoadDocument(doc)
	var container onerender.NodeID
	for n := range doc.Root().Descendants() {
		if v, _ := n.Get("id"); v == "s" {
			container = page.NodeOf(n)
		}
	}
	show := func() {
		for _, c := range page.ScrollControls(container) {
			fmt.Println(c.Role, c.Name, "disabled:", c.Disabled, "current:", c.Current)
		}
	}
	show()
	page.PerformScrollControl(page.ScrollControls(container)[4].Node)
	_, y := page.ScrollOffset(container)
	fmt.Println("scrollTop", y)
	show()
	// Output:
	// navigation  disabled: false current: false
	// link dot disabled: false current: true
	// link dot disabled: false current: false
	// link dot disabled: false current: false
	// button Down disabled: false current: false
	// scrollTop 87
	// navigation  disabled: false current: false
	// link dot disabled: false current: false
	// link dot disabled: false current: true
	// link dot disabled: false current: false
	// button Down disabled: false current: false
}

// InputDevices tells the page which pointing devices the host has: a laptop
// with a touch screen matches both (any-pointer: fine) and (any-pointer: coarse).
func ExamplePage_SetInputDevices() {
	doc, _ := onehtml.ParseBytes([]byte(`<html><body></body></html>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300, Fonts: exampleFonts()})
	_ = page.LoadDocument(doc)
	query := func(q string) bool {
		w, _ := page.MatchMedia(q)
		return w.Matches()
	}
	fmt.Println(query("(any-pointer: fine)"), query("(any-pointer: coarse)"))
	page.SetInputDevices(onerender.DevicesMouseAndTouch)
	fmt.Println(query("(any-pointer: fine)"), query("(any-pointer: coarse)"))
	page.SetInputDevices(onerender.DevicesTouch)
	fmt.Println(query("(any-pointer: fine)"), query("(any-pointer: coarse)"), query("(any-hover: hover)"))
	// Output:
	// true false
	// true true
	// false true false
}

// A button with commandfor and command acts on another element after a
// cancelable command event.
func ExamplePage_Activate_command() {
	doc, _ := onehtml.ParseBytes([]byte(`<html><body>
<button id=b commandfor=p command=toggle-popover>menu</button><div id=p popover>items</div></body></html>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300, Fonts: exampleFonts()})
	_ = page.LoadDocument(doc)
	var button, menu onerender.NodeID
	for n := range doc.Root().Descendants() {
		switch v, _ := n.Get("id"); v {
		case "b":
			button = page.NodeOf(n)
		case "p":
			menu = page.NodeOf(n)
		}
	}
	page.AddEventListener(menu, onerender.EventCommand, func(e *onerender.Event) {
		fmt.Println(e.Interface(), e.Command, e.Source == button)
	}, onerender.ListenerOptions{})
	page.Activate(button)
	fmt.Println("showing:", page.InTopLayer(menu))
	page.Activate(button)
	fmt.Println("showing:", page.InTopLayer(menu))
	// Output:
	// CommandEvent toggle-popover true
	// showing: true
	// CommandEvent toggle-popover true
	// showing: false
}

// In tabs mode, a scroll container's marker group is a tab list, its markers
// are tabs and the elements they mark are tab panels.
func ExamplePage_ScrollControls_tabs() {
	doc, _ := onehtml.ParseBytes([]byte(`<html><head><style>
#s{overflow:auto;height:100px;width:200px;scroll-marker-group:tabs before}
#s::scroll-marker-group{display:flex;height:14px}
#s div{height:80px}
#s div::scroll-marker{content:"dot";display:block}
</style></head><body style="margin:0"><div id=s><div></div><div></div></div></body></html>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300, Fonts: exampleFonts()})
	_ = page.LoadDocument(doc)
	var container onerender.NodeID
	for n := range doc.Root().Descendants() {
		if v, _ := n.Get("id"); v == "s" {
			container = page.NodeOf(n)
		}
	}
	for _, c := range page.ScrollControls(container) {
		fmt.Println(c.Role, "selected:", c.Current, "panel:", c.ElementRole, c.ElementHidden)
	}
	// Output:
	// tablist selected: false panel:  false
	// tab selected: true panel: tabpanel false
	// tab selected: false panel: tabpanel true
}

// IsOverScrollbar tells a host whether a press lands on a classic scroll bar,
// so that it can leave its text selection alone.
func ExamplePage_IsOverScrollbar() {
	doc, _ := onehtml.ParseBytes([]byte(`<html><body style="margin:0">
<div style="width:200px;height:100px;overflow:scroll"><div style="height:400px"></div></div></body></html>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300, Fonts: exampleFonts(), Scrollbars: onerender.ScrollbarsClassic})
	_ = page.LoadDocument(doc)
	fmt.Println("bar:", page.IsOverScrollbar(192, 40))
	fmt.Println("content:", page.IsOverScrollbar(100, 40))
	// Output:
	// bar: true
	// content: false
}
