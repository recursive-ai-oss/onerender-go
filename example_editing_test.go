package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onerender"
)

// An editor host: a contenteditable element takes focus, typing and the
// editing keys change the document through its change set, and the host reads
// the markup back from the page.
func ExamplePage_editingHost() {
	page := examplePage(`<body style="margin:0;font:16px Liberation Sans"><div id=ed contenteditable style="width:300px"><p>Hello world</p></div>`, 400, 200)
	var host onerender.NodeID
	for id := onerender.NodeID(1); int(id) < page.Tree().Len(); id++ {
		if v, ok := page.Tree().Attr(id, "id"); ok && v == "ed" {
			host = id
		}
	}
	page.Focus(host, onerender.FocusOptions{FromKeyboard: true})

	// beforeinput can veto an edit and says what it is about to do.
	page.AddEventListener(host, onerender.EventBeforeInput, func(e *onerender.Event) {
		fmt.Printf("beforeinput %s %q\n", e.InputType, e.Data)
	}, onerender.ListenerOptions{})

	for _, k := range []onerender.KeyInput{{Key: "H"}, {Key: "i"}, {Key: "Enter"}} {
		page.KeyDown(k)
		page.KeyUp(k)
	}
	page.ToggleFormat(onerender.FormatBold)
	page.InsertText("bold")
	fmt.Println(page.DOMNode(host).InnerHTML())

	page.Undo()
	fmt.Println(page.DOMNode(host).InnerHTML())
	// Output:
	// beforeinput insertText "H"
	// beforeinput insertText "i"
	// beforeinput insertParagraph ""
	// beforeinput formatBold ""
	// beforeinput insertText "bold"
	// <p>Hi</p><p><b>bold</b>Hello world</p>
	// beforeinput historyUndo ""
	// <p>Hi</p><p>Hello world</p>
}
