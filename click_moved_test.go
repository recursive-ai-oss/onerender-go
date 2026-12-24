package onerender

import (
	"slices"
	"testing"

	"recursiveai.org/go/onehtml"
)

// Buttons, labels and summaries look again at where the clicked node is once
// the click listeners have run.
func TestClickedNodeMovedByListener(t *testing.T) {
	const src = `<form id=f><button id=b><span id=x>go</span> on</button></form>` +
		`<label id=l><span id=y>pick</span> <input type=checkbox id=c> <button type=button id=in>in</button> <a href=#a id=a><i id=z>to</i></a></label>` +
		`<details id=d><summary><span id=s>more</span></summary></details><div id=out></div>`
	type edit func(ed *onehtml.Editor, el func(string) onehtml.Node) error
	remove := func(id string) edit {
		return func(ed *onehtml.Editor, el func(string) onehtml.Node) error { return ed.Remove(el(id)) }
	}
	move := func(id, to string) edit {
		return func(ed *onehtml.Editor, el func(string) onehtml.Node) error { return ed.AppendChild(el(to), el(id)) }
	}
	for _, c := range []struct {
		name, click string
		edit        edit
		submits     bool
		checked     bool
		open        bool
	}{
		{"button, node removed", "x", remove("x"), true, false, false},
		{"button, node moved out", "x", move("x", "out"), false, false, false},
		{"label, node moved out", "y", move("y", "out"), false, true, false},
		{"label, node moved under a button", "y", move("y", "in"), false, true, false},
		{"label, link loses its href", "z", func(ed *onehtml.Editor, el func(string) onehtml.Node) error {
			return ed.RemoveAttribute(el("a"), "href")
		}, false, true, false},
		{"label, link kept", "z", nil, false, false, false},
		{"summary, node removed", "s", remove("s"), false, false, true},
		{"summary, node moved out", "s", move("s", "out"), false, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := editedPage(t, src, 600, 400)
			submits := false
			p.AddEventListener(byID(t, p, "f"), "submit", func(e *Event) { submits = true; e.PreventDefault() }, ListenerOptions{})
			p.AddEventListener(byID(t, p, c.click), "click", func(*Event) {
				if c.edit != nil {
					editDocument(t, p, c.edit)
				}
			}, ListenerOptions{Once: true})
			p.Activate(byID(t, p, c.click))
			st, _ := p.State(byID(t, p, "c"))
			open := p.hasAttr(byID(t, p, "d"), "open")
			if submits != c.submits || st.Checked != c.checked || open != c.open {
				t.Errorf("submitted %v, checked %v, open %v; want %v, %v, %v", submits, st.Checked, open, c.submits, c.checked, c.open)
			}
		})
	}
}

// A second summary, or one outside a details element, that the listeners make
// the summary opens it.
func TestSummaryMadeByClickListener(t *testing.T) {
	p := editedPage(t, `<details id=d open><summary id=a>a</summary><summary id=b>b</summary></details>`+
		`<details id=e>body</details><summary id=loose>c</summary>`, 300, 300)
	for _, c := range []struct {
		click, details string
		want           bool
		edit           func(ed *onehtml.Editor, el func(string) onehtml.Node) error
	}{
		{"b", "d", false, func(ed *onehtml.Editor, el func(string) onehtml.Node) error { return ed.Remove(el("a")) }},
		{"loose", "e", true, func(ed *onehtml.Editor, el func(string) onehtml.Node) error {
			return ed.AppendChild(el("e"), el("loose"))
		}},
	} {
		p.AddEventListener(byID(t, p, c.click), "click", func(*Event) { editDocument(t, p, c.edit) }, ListenerOptions{Once: true})
		p.Activate(byID(t, p, c.click))
		if got := p.hasAttr(byID(t, p, c.details), "open"); got != c.want {
			t.Errorf("after a click on %s: details %s open = %v, want %v", c.click, c.details, got, c.want)
		}
	}
}

// A field that a listener turns into a checkbox sends no input or change, and
// a colour input a listener removes opens no picker.
func TestActivationAfterKindOrPlaceChange(t *testing.T) {
	p := newTestPage(t, `<input id=t value=v><input type=color id=c>`, 300, 300)
	var log []string
	for _, typ := range []string{"input", "change"} {
		p.AddEventListener(NodeDocument, typ, func(e *Event) { log = append(log, e.Type) }, ListenerOptions{})
	}
	p.AddEventListener(byID(t, p, "t"), "click", func(*Event) {
		editDocument(t, p, func(ed *onehtml.Editor, el func(string) onehtml.Node) error {
			return ed.SetAttribute(el("t"), "type", "checkbox")
		})
	}, ListenerOptions{Once: true})
	p.Activate(byID(t, p, "t"))
	if len(log) != 0 {
		t.Errorf("events %v", log)
	}
	color := byID(t, p, "c")
	p.AddEventListener(color, "click", func(*Event) {
		editDocument(t, p, func(ed *onehtml.Editor, el func(string) onehtml.Node) error { return ed.Remove(el("c")) })
	}, ListenerOptions{Once: true})
	p.Activate(color)
	if open := p.in().open; open != NoNode {
		t.Errorf("a removed colour input opened its picker (%v)", open)
	}
}

// editedPage is a page whose host makes the page's own attribute changes too.
func editedPage(t *testing.T, src string, w, h float64) *Page {
	t.Helper()
	p := newTestPage(t, src, w, h)
	p.SetAttributeEditor(func(a AttributeEdit) {
		editDocument(t, p, func(ed *onehtml.Editor, _ func(string) onehtml.Node) error {
			if a.Remove {
				return ed.RemoveAttribute(p.DOMNode(a.Node), a.Name)
			}
			return ed.SetAttribute(p.DOMNode(a.Node), a.Name, a.Value)
		})
	})
	return p
}

func editDocument(t *testing.T, p *Page, edit func(*onehtml.Editor, func(string) onehtml.Node) error) {
	t.Helper()
	doc := p.Document()
	ed := doc.Edit()
	if err := edit(ed, doc.ElementByID); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
}

// Keys on a closed drop-down, as browsers on Linux take them.
func TestClosedSelectKeys(t *testing.T) {
	for _, c := range []struct {
		key      string
		mods     Modifiers
		opens    bool
		selected int
	}{
		{"Enter", 0, true, 1},
		{"Enter", ModShift, true, 1},
		{"Enter", ModControl, false, 1},
		{"Enter", ModAlt, false, 1},
		{" ", 0, true, 1},
		{"F4", 0, true, 1},
		{"F4", ModAlt, false, 1},
		{"ArrowDown", ModAlt, true, 1},
		{"ArrowUp", ModAlt, true, 1},
		{"ArrowDown", 0, false, 2},
		{"ArrowRight", 0, false, 2},
		{"ArrowLeft", 0, false, 0},
		{"d", 0, false, 3},
		{"Escape", 0, false, 1},
	} {
		p := newTestPage(t, `<form id=f><select id=s><option>a<option selected>b<option>c<option>d</select><button>go</button></form>`, 300, 200)
		s := byID(t, p, "s")
		var log []string
		for _, typ := range []string{"keyup", "submit"} {
			p.AddEventListener(byID(t, p, "f"), typ, func(e *Event) { log = append(log, e.Type) }, ListenerOptions{})
		}
		p.Focus(s, FocusOptions{})
		p.KeyDown(KeyInput{Key: c.key, Modifiers: c.mods})
		p.KeyUp(KeyInput{Key: c.key, Modifiers: c.mods})
		_, _, open := p.SelectPopup(s)
		st, _ := p.State(s)
		// an open list keeps the release of the key that opened it
		var want []string
		if !c.opens {
			want = []string{"keyup"}
		}
		if open != c.opens || st.SelectedIndex != c.selected || !slices.Equal(log, want) {
			t.Errorf("%q with %v: open %v, selected %d, events %v; want %v, %d, %v", c.key, c.mods, open, st.SelectedIndex, log, c.opens, c.selected, want)
		}
	}
}
