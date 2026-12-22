package onerender

import "testing"

// An application host can keep a dialog's cancel cancelable for a user who has
// pressed nothing, by a close request and by a press outside the dialog.
func TestDialogCancelAlwaysCancelable(t *testing.T) {
	for _, always := range []bool{false, true} {
		p := NewPage(Options{Width: 400, Height: 300, DialogCancelAlwaysCancelable: always})
		doc := parseHTML(t, `<body><dialog id=d closedby=any>x</dialog>`)
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		d := p.NodeOf(doc.ElementByID("d"))
		var cancelable []bool
		p.AddEventListener(d, EventCancel, func(e *Event) {
			cancelable = append(cancelable, e.Cancelable)
			e.PreventDefault()
		}, ListenerOptions{})
		if err := p.ShowModal(d); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			p.RequestClose()
		}
		if open := p.topIndex(d) >= 0; open != always {
			t.Errorf("always %v: the dialog is open: %v", always, open)
		}
		for _, c := range cancelable {
			if c != always {
				t.Errorf("always %v: cancel events cancelable: %v", always, cancelable)
				break
			}
		}
	}
}
