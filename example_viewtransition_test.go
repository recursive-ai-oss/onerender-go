package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A view transition wraps a change of the page: the engine captures the named
// elements, the host's function changes the document, and the old and new
// states animate on the host's clock. The group of a name moves and resizes
// from the old border box to the new one; read it with ResolvedValue and the
// pseudo-element's name.
func ExamplePage_StartViewTransition() {
	doc, _ := onehtml.ParseBytes([]byte(`<style>body{margin:0}
#card{position:absolute;left:0;top:0;width:100px;height:100px;view-transition-name:card}
#card.moved{left:200px;width:200px}</style><div id=card></div>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300})
	_ = page.LoadDocument(doc)
	vt := page.StartViewTransition(func() error {
		edit := doc.Edit()
		_ = edit.SetAttribute(doc.ElementByID("card"), "class", "moved")
		changes := edit.Commit()
		_, err := page.Update(changes.New, changes)
		return err
	}, onerender.ViewTransitionOptions{})
	root := page.Tree().Root()
	for _, ms := range []float64{0, 125, 250} {
		page.SetTime(ms)
		width, _ := page.ResolvedValue(root, "view-transition-group(card)", "width")
		fmt.Printf("t=%gms %s width=%q\n", ms, vt.State(), width)
	}
	// Output:
	// t=0ms running width="100px"
	// t=125ms running width="180.24px"
	// t=250ms finished width=""
}
