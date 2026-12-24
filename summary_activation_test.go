package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

// Whether a clicked summary still opens and closes its details element is
// asked after the click listeners, so one that removes or moves the summary
// leaves the details as it was.
func TestSummaryMovedByClickListener(t *testing.T) {
	const src = `<details id=d><summary id=s><span id=sp>more</span></summary>body</details>` +
		`<details id=e>other</details><div id=out><summary id=spare>spare</summary></div>`
	type edit func(p *Page, ed *onehtml.Editor, el func(string) onehtml.Node) error
	for _, c := range []struct {
		name string
		edit edit
		d, e bool
	}{
		{"left alone", nil, true, false},
		{"summary removed", func(_ *Page, ed *onehtml.Editor, el func(string) onehtml.Node) error {
			return ed.Remove(el("s"))
		}, false, false},
		{"moved out of the details", func(_ *Page, ed *onehtml.Editor, el func(string) onehtml.Node) error {
			return ed.AppendChild(el("out"), el("s"))
		}, false, false},
		{"moved into another details", func(_ *Page, ed *onehtml.Editor, el func(string) onehtml.Node) error {
			return ed.AppendChild(el("e"), el("s"))
		}, false, true},
		{"another summary put before it", func(_ *Page, ed *onehtml.Editor, el func(string) onehtml.Node) error {
			return ed.InsertBefore(el("d"), el("spare"), el("s"))
		}, false, false},
	} {
		for _, how := range []string{"pointer", "click()", "Enter"} {
			t.Run(c.name+"/"+how, func(t *testing.T) {
				p := newTestPage(t, src, 300, 300)
				p.SetAttributeEditor(func(e AttributeEdit) {
					doc := p.Document()
					ed := doc.Edit()
					err := ed.SetAttribute(p.DOMNode(e.Node), e.Name, e.Value)
					if e.Remove {
						err = ed.RemoveAttribute(p.DOMNode(e.Node), e.Name)
					}
					if err != nil {
						t.Fatal(err)
					}
					cs := ed.Commit()
					if _, err := p.Update(cs.New, cs); err != nil {
						t.Fatal(err)
					}
				})
				p.AddEventListener(byID(t, p, "s"), "click", func(*Event) {
					if c.edit == nil {
						return
					}
					doc := p.Document()
					ed := doc.Edit()
					if err := c.edit(p, ed, doc.ElementByID); err != nil {
						t.Fatal(err)
					}
					cs := ed.Commit()
					if _, err := p.Update(cs.New, cs); err != nil {
						t.Fatal(err)
					}
				}, ListenerOptions{})
				switch how {
				case "pointer":
					clickOn(t, p, "sp", false)
				case "click()":
					p.Activate(byID(t, p, "s"))
				case "Enter":
					p.Focus(byID(t, p, "s"), FocusOptions{})
					p.KeyDown(KeyInput{Key: "Enter"})
					p.KeyUp(KeyInput{Key: "Enter"})
				}
				for id, want := range map[string]bool{"d": c.d, "e": c.e} {
					if got := p.hasAttr(byID(t, p, id), "open"); got != want {
						t.Errorf("details %s open = %v, want %v", id, got, want)
					}
				}
			})
		}
	}
}
