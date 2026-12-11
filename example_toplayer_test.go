package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A popover is hidden until the host shows it. Showing it puts it in the top
// layer, where it matches :popover-open, gets display from the user-agent
// rules and paints above the page.
func ExamplePage_ShowPopover() {
	doc, _ := onehtml.ParseBytes([]byte(`<div id=p popover style="width:50px;height:20px"></div>`))
	page := onerender.NewPage(onerender.Options{Width: 200, Height: 100})
	_ = page.LoadDocument(doc)
	id := page.NodeOf(doc.ElementByID("p"))
	show := func(label string) {
		display, _ := page.ResolvedValue(id, "", "display")
		overlay, _ := page.ResolvedValue(id, "", "overlay")
		fmt.Printf("%s: display=%s overlay=%s top layer=%d\n", label, display, overlay, len(page.TopLayer()))
	}
	show("hidden")
	_ = page.ShowPopover(id)
	show("showing")
	_ = page.HidePopover(id)
	show("hidden again")
	// Output:
	// hidden: display=none overlay=none top layer=0
	// showing: display=block overlay=auto top layer=1
	// hidden again: display=none overlay=none top layer=0
}

// Opening a dialog fires a cancelable beforetoggle at once and toggle at the
// next frame; closing it fires beforetoggle, toggle and close.
func ExamplePage_ShowDialog() {
	doc, _ := onehtml.ParseBytes([]byte(`<dialog id=d open style="width:50px;height:20px"></dialog>`))
	page := onerender.NewPage(onerender.Options{Width: 200, Height: 100})
	_ = page.LoadDocument(doc)
	id := page.NodeOf(doc.ElementByID("d"))
	for _, typ := range []string{onerender.EventBeforeToggle, onerender.EventToggle, onerender.EventClose} {
		page.AddEventListener(id, typ, func(e *onerender.Event) {
			fmt.Println(e.Type, e.OldState, e.NewState)
		}, onerender.ListenerOptions{})
	}
	_ = page.ShowModal(id)
	page.Frame()
	page.CloseDialog(id, "", false)
	page.Frame()
	// Output:
	// beforetoggle closed open
	// toggle closed open
	// beforetoggle open closed
	// toggle open closed
	// close
}
