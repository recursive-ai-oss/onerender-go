package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onerender"
)

// Find in page: the host owns the search bar, the page finds the text across
// inline elements, highlights it and moves between matches.
func ExamplePage_FindText() {
	page := examplePage(`<body style="margin:0;font:16px Liberation Sans"><p>Find <b>the</b> needle, then the NEEDLE.</p><p>needle</p>`, 400, 200)
	n := page.FindText("needle", onerender.FindOptions{})
	fmt.Println("matches:", n, "active:", page.FindActive())
	page.FindNext()
	fmt.Println("after next:", page.FindActive())
	n = page.FindText("needle", onerender.FindOptions{MatchCase: true})
	fmt.Println("case sensitive:", n)
	n = page.FindText("the needle", onerender.FindOptions{})
	fmt.Println("across the b element:", n)
	page.ClearFind()
	fmt.Println("cleared:", page.FindCount())
	// Output:
	// matches: 3 active: 0
	// after next: 1
	// case sensitive: 2
	// across the b element: 2
	// cleared: 0
}

// Finding text inside a closed details element opens it, and hidden=until-found
// content is revealed after a beforematch event. The page changes the document
// through the attribute editor the host supplies.
func ExamplePage_SetAttributeEditor() {
	page := examplePage(`<body style="margin:0;font:16px Liberation Sans"><details id=d><summary>more</summary>secret</details>`, 400, 200)
	page.SetAttributeEditor(func(e onerender.AttributeEdit) {
		// The host makes the change in its document and commits it.
		fmt.Printf("edit %s remove=%v\n", e.Name, e.Remove)
	})
	fmt.Println("matches:", page.FindText("secret", onerender.FindOptions{}))
	// Output:
	// edit open remove=false
	// matches: 1
}

// A form nobody canceled hands its entries to the host, after formdata
// listeners had their say.
func ExamplePage_SetSubmitHandler() {
	page := examplePage(`<form id=f action="/go" method=post><input name=q value="a b"><button id=go name=b value=1>go</button></form>`, 300, 100)
	page.SetSubmitHandler(func(s onerender.FormSubmission) {
		fmt.Println(s.Method, s.Action)
		for _, e := range s.Entries {
			fmt.Printf("%s=%s\n", e.Name, e.Value)
		}
	})
	page.AddEventListener(exampleNode(page, "f"), onerender.EventFormData, func(e *onerender.Event) { e.FormData.Append("extra", "1") }, onerender.ListenerOptions{})
	page.Activate(exampleNode(page, "go"))
	// Output:
	// post /go
	// q=a b
	// b=1
	// extra=1
}

// The host marks a control it filled in; the page matches :autofill until the
// user edits it.
func ExamplePage_SetAutofilled() {
	page := examplePage(`<style>input:autofill{--filled:yes}</style><input id=i value=x>`, 300, 100)
	id := exampleNode(page, "i")
	page.SetAutofilled(id, true)
	c, _ := page.ResolvedValue(id, "", "--filled")
	fmt.Printf("autofilled: %v %q\n", page.Autofilled(id), c)
	page.Focus(id, onerender.FocusOptions{})
	page.KeyDown(onerender.KeyInput{Key: "a"})
	page.KeyUp(onerender.KeyInput{Key: "a"})
	c, _ = page.ResolvedValue(id, "", "--filled")
	fmt.Printf("after typing: %v %q\n", page.Autofilled(id), c)
	// Output:
	// autofilled: true "yes"
	// after typing: false ""
}

// A textarea has a resize handle in its corner; the host shows a resize
// cursor over it, and dragging it sets the size.
func ExamplePage_IsOverResizeHandle() {
	page := examplePage(`<body style="margin:0"><textarea style="display:block;margin:0;border:0;padding:0;width:100px;height:60px"></textarea>`, 300, 200)
	fmt.Println(page.IsOverResizeHandle(95, 55), page.IsOverResizeHandle(10, 10))
	page.Pointer(onerender.PointerInput{Action: onerender.PointerMove, X: 95, Y: 55})
	page.Pointer(onerender.PointerInput{Action: onerender.PointerDown, X: 95, Y: 55})
	page.Pointer(onerender.PointerInput{Action: onerender.PointerMove, X: 145, Y: 85})
	page.Pointer(onerender.PointerInput{Action: onerender.PointerUp, X: 145, Y: 85})
	for id := onerender.NodeID(1); int(id) < page.Tree().Len(); id++ {
		if page.Tree().Tag(id) == "textarea" {
			r, _ := page.BoundingClientRect(id)
			fmt.Println(r.W, r.H)
		}
	}
	// Output:
	// true false
	// 150 90
}

// Navigating to a fragment makes the element with that id the target, which
// matches :target.
func ExamplePage_NavigateToFragment() {
	page := examplePage(`<style>p:target{color:red}</style><p id=a>x</p>`, 300, 100)
	fmt.Println(page.NavigateToFragment("a"), page.NavigateToFragment("nothing"))
	// Output:
	// true false
}
