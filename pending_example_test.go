package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A host that loads over the network answers "not yet" and says later that
// the answer is there.
func ExamplePage_ResourceArrived() {
	files := map[string][]byte{}
	p := onerender.NewPage(onerender.Options{
		Width: 200, Height: 100,
		Resources: func(u string) ([]byte, bool) { d, ok := files[u]; return d, ok },
		Pending:   func(u string) bool { return files[u] == nil },
	})
	doc, err := onehtml.ParseBytes([]byte(`<link rel=stylesheet href=a.css><body style="margin:0"><div style="width:10px" id=d></div>`))
	if err != nil {
		panic(err)
	}
	if err := p.LoadDocument(doc); err != nil {
		panic(err)
	}
	p.Layout()
	files["a.css"] = []byte(`#d { height: 40px }`)
	p.ResourceArrived("a.css")
	p.Layout()
	n, err := doc.SelectFirst("#d")
	if err != nil {
		panic(err)
	}
	r, _ := p.BoundingClientRect(p.NodeOf(n))
	fmt.Println(r.H)
	// Output: 40
}
