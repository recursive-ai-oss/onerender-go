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

// A host shows its own option picker for a select: the request lists the
// options, and the answer commits as the user's choice.
func ExamplePage_SetSelectPicker() {
	page, ids := pickerExamplePage(`<body><select id=s><option>Red<option>Green<option>Blue</select></body>`)
	page.SetSelectPicker(func(req onerender.SelectRequest) ([]int, bool) {
		fmt.Println(len(req.Options), "options, selected", req.Selected)
		return []int{2}, true
	})
	page.AddEventListener(ids["s"], "change", func(*onerender.Event) { fmt.Println("change") }, onerender.ListenerOptions{})
	page.Activate(ids["s"])
	r, _ := page.BoundingClientRect(ids["s"])
	page.Pointer(onerender.PointerInput{Action: onerender.PointerDown, X: r.X + 5, Y: r.Y + 5})
	page.Pointer(onerender.PointerInput{Action: onerender.PointerUp, X: r.X + 5, Y: r.Y + 5})
	st, _ := page.State(ids["s"])
	fmt.Println("selected", st.SelectedIndex)
	// Output:
	// 3 options, selected 0
	// change
	// selected 2
}

// A page that stays unchanged for IdleTrimInterval of host time frees what only
// quickens its next update; the host can sleep until it is due.
func ExamplePage_NextIdleTrimTime() {
	page, _ := pickerExamplePage(`<body><p>Hello</p></body>`)
	opts := onerender.DefaultInputOptions()
	opts.IdleTrimInterval = 500
	page.SetInputOptions(opts)
	page.Advance(100)
	fmt.Println(page.NextIdleTrimTime(page.Time()))
	page.Advance(500)
	fmt.Println(page.NextIdleTrimTime(page.Time()))
	// Output:
	// 600
	// +Inf
}
