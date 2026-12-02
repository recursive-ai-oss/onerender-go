package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// Cut a strip of seven 20px lines into columns 70px tall. The paragraph's
// orphans and widows ask for two lines on each side of a break.
func ExampleFragmenter_Slice() {
	st := onerender.NewStyle()
	st.Orphans, st.Widows = 2, 2
	para := &onerender.Fragment{Kind: onerender.FragBox, Box: &onerender.Box{Kind: onerender.BoxBlock, Style: st}, H: 140}
	for i := 0; i < 7; i++ {
		para.Children = append(para.Children, &onerender.Fragment{Kind: onerender.FragLine, Y: float64(i) * 20, H: 20})
	}
	root := &onerender.Fragment{Kind: onerender.FragBox, Box: &onerender.Box{Style: onerender.NewStyle()}, Children: []*onerender.Fragment{para}, H: 140}

	fr := onerender.CollectBreaks(root, onerender.FragmentColumns, 32)
	for _, c := range fr.Slice(func(int) float64 { return 70 }, 10) {
		fmt.Println(c.Start, c.End)
	}
	// Output:
	// 0 60
	// 60 100
	// 100 140
}

// A box that may not break inside moves to the next column when it does not
// fit; with column-fill: auto the columns fill one after the other and the
// third one is added past the container.
func Example_multiColumn() {
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0">
<div style="width:210px;column-count:2;column-gap:10px;column-fill:auto;height:50px">
 <div id=a style="height:30px;break-inside:avoid"></div><div id=b style="height:30px;break-inside:avoid"></div><div id=c style="height:30px;break-inside:avoid"></div>
</div>`))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300})
	_ = page.LoadDocument(doc)
	page.Layout()
	for _, id := range []string{"a", "b", "c"} {
		for n := range doc.DocumentElement().Descendants() {
			if v, _ := n.Get("id"); v == id {
				r, _ := page.BoundingClientRect(page.NodeOf(n))
				fmt.Println(id, r.X, r.Y)
			}
		}
	}
	// Output:
	// a 0 0
	// b 110 0
	// c 220 0
}
