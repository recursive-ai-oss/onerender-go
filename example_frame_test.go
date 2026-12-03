package onerender_test

import (
	"fmt"
	"image"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// The frame loop of an interactive host: advance the clock, feed input, look at
// the [onerender.Change] each call reports, paint or patch only when it says
// to, and redraw only the damaged rectangle.
func ExamplePage_frameLoop() {
	doc, _ := onehtml.ParseBytes([]byte(`<style>
 body { margin: 0 }
 #btn { position: absolute; left: 10px; top: 10px; width: 40px; height: 20px; background: #3366cc }
 #btn:hover { background: #cc3333 }
 #dot { position: absolute; left: 0; top: 40px; width: 10px; height: 10px; background: #000;
        animation: move 1s linear infinite }
 @keyframes move { from { transform: translateX(0) } to { transform: translateX(100px) } }
</style><div id=btn></div><div id=dot></div>`))
	page := onerender.NewPage(onerender.Options{Width: 120, Height: 60})
	if err := page.LoadDocument(doc); err != nil {
		panic(err)
	}
	btn := page.NodeOf(doc.DocumentElement().LastChild().FirstChild())
	page.AddEventListener(btn, onerender.EventClick, func(e *onerender.Event) {
		fmt.Println("click at", e.ClientX, e.ClientY)
	}, onerender.ListenerOptions{})

	list := onerender.NewRetainedList()
	img := image.NewNRGBA(image.Rect(0, 0, 120, 60))
	paint := func() {
		if err := page.Paint(list.Begin(), onerender.PaintOptions{}); err != nil {
			panic(err)
		}
		if err := list.Commit(); err != nil {
			panic(err)
		}
	}

	// The first frame paints everything and draws the whole surface.
	page.SetTime(0)
	paint()
	if err := raster.Draw(img, list.Current(), raster.Options{}); err != nil {
		panic(err)
	}
	list.ClearDamage()

	// frame runs one turn of the loop: dt ms have passed, and input is
	// whatever the host received since the last turn.
	frame := func(dt float64, input func() onerender.Change) {
		change := page.Advance(dt)
		if input != nil {
			if c := input(); c > change {
				change = c
			}
		}
		switch change {
		case onerender.ChangePatch:
			// Only animated transforms and opacities moved: patch the list.
			if page.PatchAnimations(list.Current(), list.Damage()) {
				paint()
			}
		case onerender.ChangeRepaint, onerender.ChangeRelayout:
			paint()
		}
		page.Frame() // dispatch the scroll events queued since the last frame
		if d := list.Damage(); !d.Empty() {
			// Redraw only what changed.
			if err := raster.DrawRegion(img, d.Rectangle(1), list.Current(), raster.Options{}); err != nil {
				panic(err)
			}
			fmt.Printf("t=%v %v: redrew %v\n", page.Time(), change, d.Rectangle(1))
			list.ClearDamage()
		} else {
			fmt.Printf("t=%v %v: nothing to draw\n", page.Time(), change)
		}
	}

	frame(250, nil)
	frame(250, func() onerender.Change {
		return page.Pointer(onerender.PointerInput{Action: onerender.PointerMove, X: 20, Y: 20})
	})
	frame(16, func() onerender.Change {
		page.Pointer(onerender.PointerInput{Action: onerender.PointerDown, X: 20, Y: 20})
		return page.Pointer(onerender.PointerInput{Action: onerender.PointerUp, X: 20, Y: 20})
	})
	fmt.Println("button pixel:", img.NRGBAAt(20, 20))
	// Output:
	// t=250 patch: redrew (0,40)-(35,50)
	// t=500 relayout: redrew (10,10)-(60,50)
	// click at 20 20
	// t=516 repaint: redrew (50,40)-(62,50)
	// button pixel: {204 51 51 255}
}
