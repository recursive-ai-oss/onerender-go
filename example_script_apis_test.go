package onerender_test

import (
	"fmt"
	"math"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

func scriptAPIPage(html string) (*onerender.Page, func(id string) onerender.NodeID) {
	doc, _ := onehtml.ParseBytes([]byte(html))
	page := onerender.NewPage(onerender.Options{Width: 400, Height: 300, Fonts: exampleFonts()})
	_ = page.LoadDocument(doc)
	return page, func(id string) onerender.NodeID {
		for n := range doc.Root().Descendants() {
			if v, _ := n.Get("id"); v == id {
				return page.NodeOf(n)
			}
		}
		return onerender.NoNode
	}
}

// CheckVisibility tells whether an element is rendered, optionally also
// counting opacity, visibility and skipped content as hiding it.
func ExamplePage_CheckVisibility() {
	page, id := scriptAPIPage(`<body><p id=shown>a</p><p id=gone style="display:none">b</p><p id=clear style="opacity:0">c</p></body>`)
	strict := onerender.VisibilityOptions{CheckOpacity: true, CheckVisibilityCSS: true}
	for _, name := range []string{"shown", "gone", "clear"} {
		fmt.Println(name, page.CheckVisibility(id(name), onerender.VisibilityOptions{}), page.CheckVisibility(id(name), strict))
	}
	// Output:
	// shown true true
	// gone false false
	// clear true false
}

// Intersection reports what an IntersectionObserver would first deliver for
// an element: its box cut by the clipping ancestors and the root.
func ExamplePage_Intersection() {
	page, id := scriptAPIPage(`<body style="margin:0"><div id=box style="width:200px;height:200px;margin-top:250px"></div></body>`)
	r, err := page.Intersection(id("box"), onerender.IntersectionOptions{Thresholds: []float64{0, 0.5, 1}})
	fmt.Println(err, r.IsIntersecting, r.Ratio, r.ThresholdIndex, r.IntersectionRect)
	// Output:
	// <nil> true 0.25 1 {0 250 200 50}
}

// ScrollIntoViewWith places an element in the scrollport as the options say;
// a smooth scroll moves as the host clock advances.
func ExamplePage_ScrollIntoViewWith() {
	page, id := scriptAPIPage(`<body style="margin:0"><div id=s style="width:100px;height:100px;overflow:auto"><div style="height:500px"><div id=t style="margin-top:300px;height:20px"></div></div></div></body>`)
	page.ScrollIntoViewWith(id("t"), onerender.ScrollIntoViewOptions{Block: onerender.ScrollAlignCenter})
	_, y := page.ScrollOffset(id("s"))
	fmt.Println("centred:", y)
	page.ScrollToWith(id("s"), 0, 0, onerender.ScrollOptions{Behavior: onerender.ScrollBehaviorSmooth})
	page.Advance(10)
	_, mid := page.ScrollOffset(id("s"))
	page.Advance(1000)
	_, end := page.ScrollOffset(id("s"))
	fmt.Println("moving:", mid < y && mid > 0, "end:", end)
	// Output:
	// centred: 260
	// moving: true end: 0
}

// Animate plays a keyframe effect on an element; the Animation it returns
// pauses, seeks and finishes as the Web Animations interface does.
func ExamplePage_Animate() {
	page, id := scriptAPIPage(`<body><div id=d style="width:100px;height:20px"></div></body>`)
	a, err := page.Animate(id("d"),
		[]onerender.Keyframe{{Values: map[string]string{"opacity": "0"}}, {Values: map[string]string{"opacity": "1"}}},
		onerender.AnimateOptions{AnimationTiming: onerender.AnimationTiming{Duration: 1000, Fill: onerender.FillForwards}})
	if err != nil {
		fmt.Println(err)
		return
	}
	a.Pause()
	a.SetCurrentTime(250)
	progress, _ := a.ComputedTiming().Progress()
	fmt.Println(a.PlayState() == onerender.PlayStatePaused, math.Round(progress*100)/100)
	a.Finish()
	fmt.Println(a.PlayState() == onerender.PlayStateFinished, len(page.Animations(onerender.NoNode, false)))
	// Output:
	// true 0.25
	// true 1
}
