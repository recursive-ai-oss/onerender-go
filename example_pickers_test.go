package onerender_test

import (
	"fmt"
	"time"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

func pickerExamplePage(src string) (*onerender.Page, map[string]onerender.NodeID) {
	doc, _ := onehtml.ParseBytes([]byte(src))
	page := onerender.NewPage(onerender.Options{Width: 480, Height: 300})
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

// A date input takes its value a field at a time. Digits fill the month, the
// day and the year in turn; Alt+Down opens a calendar that the arrow keys and
// Enter operate. Each change of the value fires input and change.
func ExamplePage_SetToday() {
	page, ids := pickerExamplePage(`<body><input id=d type=date></body>`)
	d := ids["d"]
	changes := 0
	page.AddEventListener(d, "change", func(*onerender.Event) { changes++ }, onerender.ListenerOptions{})

	page.SetToday(time.Date(2026, time.March, 9, 0, 0, 0, 0, time.UTC))
	page.Focus(d, onerender.FocusOptions{FromKeyboard: true})
	for _, k := range "0309" {
		page.KeyDown(onerender.KeyInput{Key: string(k)})
	}
	page.KeyDown(onerender.KeyInput{Key: "ArrowDown", Modifiers: onerender.ModAlt})
	st, _ := page.State(d)
	fmt.Println("calendar open:", st.Open)
	page.KeyDown(onerender.KeyInput{Key: "ArrowRight"})
	page.KeyDown(onerender.KeyInput{Key: "Enter"})
	st, _ = page.State(d)
	fmt.Println("value:", st.Value, "open:", st.Open)
	page.KeyUp(onerender.KeyInput{Key: "Enter"}) // the choice's change event follows the release
	// The year was empty while the digits went in, so the value became valid
	// only once the calendar chose a day from today's month.
	fmt.Println("change events:", changes)
	// Output:
	// calendar open: true
	// value: 2026-03-10 open: false
	// change events: 1
}

// A file input never opens a dialog itself: the host's chooser answers the
// request, which carries the accept and multiple attributes.
func ExamplePage_SetFileChooser() {
	page, ids := pickerExamplePage(`<body><input id=f type=file accept=".png, image/jpeg" multiple></body>`)
	page.SetFileChooser(func(req onerender.FileRequest) ([]onerender.File, error) {
		fmt.Println("accept:", req.Accept, "multiple:", req.Multiple)
		return []onerender.File{{Name: "a.png", Size: 12}, {Name: "b.png", Size: 30}}, nil
	})
	page.AddEventListener(ids["f"], "change", func(*onerender.Event) { fmt.Println("change") }, onerender.ListenerOptions{})
	page.Activate(ids["f"])
	for _, f := range page.Files(ids["f"]) {
		fmt.Println(f.Name, f.Size)
	}
	// Output:
	// accept: [.png image/jpeg] multiple: true
	// change
	// a.png 12
	// b.png 30
}
