package onerender

import "testing"

// A page whose host gave no attribute editor makes the changes of its own
// default actions itself, in its snapshot of the document.
func TestDefaultActionsWithoutAttributeEditor(t *testing.T) {
	p := newTestPage(t, `<details name=n id=a open><summary id=s>a</summary>x</details><details name=n id=b open><summary id=t>b</summary>y</details><dialog id=d><button>ok</button></dialog><dialog id=e>e</dialog>`, 300, 200)
	open := func(want string) {
		t.Helper()
		got := ""
		for _, id := range []string{"a", "b", "d", "e"} {
			if _, ok := p.DOMNode(byID(t, p, id)).Get("open"); ok {
				got += id
			}
		}
		if got != want {
			t.Fatalf("open: %q, want %q", got, want)
		}
	}
	// A one-shot render lays out and paints, and never calls Frame.
	p.Layout()
	open("a")
	if r, _ := p.BoundingClientRect(byID(t, p, "b")); r.H > 30 {
		t.Fatalf("the second details of the name shows its content: %v", r)
	}
	p.Activate(byID(t, p, "t"))
	open("b")
	if err := p.ShowModal(byID(t, p, "d")); err != nil {
		t.Fatal(err)
	}
	open("bd")
	if r, ok := p.BoundingClientRect(byID(t, p, "d")); !ok || r.H <= 0 {
		t.Fatalf("the modal dialog has no box: %v", r)
	}
	if err := p.CloseDialog(byID(t, p, "d")); err != nil {
		t.Fatal(err)
	}
	open("b")
	if err := p.ShowDialog(byID(t, p, "e")); err != nil {
		t.Fatal(err)
	}
	open("be")
}

// A host that edits its own document and hands the changes to Update keeps
// that document: the page does not edit a snapshot of its own behind it.
func TestDefaultActionsLeaveTheHostsDocument(t *testing.T) {
	p := newTestPage(t, `<p id=p>x</p><dialog id=d></dialog>`, 300, 200)
	ed := p.Document().Edit()
	if err := ed.SetAttribute(p.DOMNode(byID(t, p, "p")), "title", "t"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	if err := p.ShowModal(byID(t, p, "d")); err != nil {
		t.Fatal(err)
	}
	if p.Document() != cs.New {
		t.Fatal("the page moved on from the host's document")
	}
}
