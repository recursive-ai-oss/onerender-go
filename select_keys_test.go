package onerender

import "testing"

// A select whose change listener edits the document keeps taking keys: the
// next arrow press moves from the option the last one chose.
func TestSelectKeysAfterListenerEdit(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=d class=a>x</div><select id=s><option>a<option>b<option>c<option>d</select>`, 300, 200)
	s := byID(t, p, "s")
	p.Focus(s, FocusOptions{})
	n := 0
	p.AddEventListener(s, "change", func(e *Event) {
		n++
		doc := p.doc
		ed := doc.Edit()
		cls := "a"
		if n%2 == 1 {
			cls = "b"
		}
		_ = ed.SetAttribute(doc.ElementByID("d"), "class", cls)
		cs := ed.Commit()
		if _, err := p.Update(cs.New, cs); err != nil {
			t.Error(err)
		}
	}, ListenerOptions{})
	for want := 1; want <= 3; want++ {
		p.KeyDown(KeyInput{Key: "ArrowDown", Code: "ArrowDown"})
		p.KeyUp(KeyInput{Key: "ArrowDown", Code: "ArrowDown"})
		p.Layout()
		s = byID(t, p, "s")
		st, _ := p.State(s)
		if st.SelectedIndex != want {
			t.Fatalf("after press %d: selected %d (changes %d)", want, st.SelectedIndex, n)
		}
	}
	if n != 3 {
		t.Fatalf("change fired %d times, want 3", n)
	}
}

const hostSelectPage = `<body style="margin:0"><select id=m style="position:absolute;left:10px;top:10px"><optgroup label=G><option value=1>one<option value=2 disabled>two</optgroup><option value=3 selected>three</select>` +
	`<select id=l multiple size=3 style="position:absolute;left:10px;top:100px"><option value=a>a<option value=b selected>b<option value=c>c</select>`

func pressAt(p *Page, r Rect) {
	x, y := r.X+r.W/2, r.Y+r.H/2
	p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
}

// A host picker is asked where a drop-down would open and for a multiple
// select pressed without a modifier, and its answer commits as a user pick.
func TestHostSelectPicker(t *testing.T) {
	p := newTestPage(t, hostSelectPage, 300, 300)
	m, l := byID(t, p, "m"), byID(t, p, "l")
	var reqs []SelectRequest
	answer := []int{0}
	p.SetSelectPicker(func(r SelectRequest) ([]int, bool) { reqs = append(reqs, r); return answer, true })
	var log []string
	for _, id := range []NodeID{m, l} {
		for _, typ := range []string{"input", "change"} {
			p.AddEventListener(id, typ, func(e *Event) { log = append(log, e.Type) }, ListenerOptions{})
		}
	}
	r, _ := p.BoundingClientRect(m)
	pressAt(p, r)
	if len(reqs) != 1 {
		t.Fatalf("%d requests", len(reqs))
	}
	q := reqs[0]
	if q.Select != m || q.Multiple || q.Selected != 2 || len(q.Options) != 3 || q.Rect != r {
		t.Fatalf("request %+v", q)
	}
	if o := q.Options[1]; o.Group != "G" || !o.Disabled || o.Value != "2" || o.Label != "two" {
		t.Fatalf("option %+v", o)
	}
	if !q.Options[2].Selected || q.Options[2].Group != "" {
		t.Fatalf("option %+v", q.Options[2])
	}
	if st, _ := p.State(m); st.SelectedIndex != 0 {
		t.Fatalf("selected %d", st.SelectedIndex)
	}
	if got := fmtLog(log); got != "input change" {
		t.Fatalf("events %s", got)
	}
	if _, _, open := p.SelectPopup(m); open {
		t.Fatal("the page opened its own list too")
	}
	// A disabled pick changes nothing.
	log = nil
	if p.ChooseSelectOptions(m, []int{1}) || len(log) != 0 {
		t.Fatal("a disabled option was picked")
	}
	// The multiple list is asked on a plain press, not with Control.
	lr, _ := p.BoundingClientRect(l)
	answer = []int{0, 2}
	pressAt(p, Rect{X: lr.X, Y: lr.Y, W: lr.W, H: 10})
	if len(reqs) != 2 || !reqs[1].Multiple || reqs[1].Selected != 1 {
		t.Fatalf("list requests %+v", reqs)
	}
	if st, _ := p.State(l); len(st.SelectedIndexes) != 2 || st.SelectedIndexes[0] != 0 || st.SelectedIndexes[1] != 2 {
		t.Fatalf("list selection %v", st.SelectedIndexes)
	}
	p.Pointer(PointerInput{Action: PointerDown, X: lr.X + 5, Y: lr.Y + 5, Modifiers: ModControl})
	p.Pointer(PointerInput{Action: PointerUp, X: lr.X + 5, Y: lr.Y + 5, Modifiers: ModControl})
	if len(reqs) != 2 {
		t.Fatal("Control-press asked the host")
	}
	// A host that declines leaves the page's own drop-down.
	p.SetSelectPicker(func(SelectRequest) ([]int, bool) { return nil, false })
	pressAt(p, r)
	if _, _, open := p.SelectPopup(m); !open {
		t.Fatal("a declined request opened no list")
	}
}

func fmtLog(l []string) string {
	s := ""
	for i, v := range l {
		if i > 0 {
			s += " "
		}
		s += v
	}
	return s
}
