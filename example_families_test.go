package onerender_test

import (
	"fmt"
	"os"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// A display list built by hand: ids are the caller's, scopes nest, and every
// item knows its bounds in root space after the transforms and clips around
// it.
func ExampleDisplayList() {
	var l onerender.DisplayList // the zero value is an empty list
	red := onerender.SolidPaint(onerender.Color{R: 1, A: 1})
	l.PushTransform(onerender.MakeItemID(1, 1, 0), onerender.Matrix{1, 0, 0, 1, 10, 20})
	l.PushClipRect(onerender.MakeItemID(1, 2, 0), onerender.Rect{W: 30, H: 30})
	l.FillRect(onerender.MakeItemID(2, 1, 0), onerender.Rect{W: 50, H: 10}, red)
	l.PopClip()
	l.PopTransform()
	if err := l.Validate(); err != nil {
		fmt.Println(err)
	}
	for i, it := range l.All() {
		fmt.Println(i, it.Kind, it.Root)
	}
	// Output:
	// 0 PushTransform {0 0 0 0}
	// 1 PushClipRect {0 0 0 0}
	// 2 FillRect {10 20 30 10}
	// 3 PopClip {0 0 0 0}
	// 4 PopTransform {0 0 0 0}
}

// Grow reserves room on a list whose size is roughly known, here a column of
// cells of one rectangle and one clip each, so that adding them does not copy
// the list again and again.
func ExampleDisplayList_Grow() {
	l := onerender.NewDisplayList()
	const cells = 500
	l.Grow(3*cells, 0) // a push, a fill and a pop for each cell
	black := onerender.SolidPaint(onerender.Color{A: 1})
	for i := range cells {
		r := onerender.Rect{Y: float64(i) * 20, W: 100, H: 20}
		l.PushClipRect(onerender.MakeItemID(uint32(i+1), 1, 0), r)
		l.FillRect(onerender.MakeItemID(uint32(i+1), 2, 0), r, black)
		l.PopClip()
	}
	fmt.Println(l.Len(), l.Validate())
	// Output: 1500 <nil>
}

// Item ids pack an owner, a part and a sub-index, so repainting an unchanged
// box gives the same id.
func ExampleMakeItemID() {
	id := onerender.MakeItemID(7, 2, 1)
	fmt.Printf("%#x\n", uint64(id))
	// Output: 0x700020001
}

// A retained list keeps the last frame, diffs the next against it and
// collects the damage; a patch changes a transform without a repaint.
func ExampleRetainedList() {
	r := onerender.NewRetainedList()
	frame := func(w float64) {
		l := r.Begin()
		l.PushTransform(1, onerender.IdentityMatrix)
		l.FillRect(2, onerender.Rect{W: w, H: 10}, onerender.SolidPaint(onerender.Color{A: 1}))
		l.PopTransform()
		if err := r.Commit(); err != nil {
			panic(err)
		}
	}
	frame(20)
	fmt.Println("first frame damages", r.Damage().Bounds())
	r.ClearDamage()
	frame(20)
	fmt.Println("same frame damages", r.Damage().Empty())
	frame(30)
	fmt.Println("wider box damages", r.Damage().Bounds())
	r.ClearDamage()
	r.PatchTransform(1, onerender.Matrix{1, 0, 0, 1, 5, 0})
	fmt.Println("patched transform damages", r.Damage().Bounds())
	// Output:
	// first frame damages {0 0 20 10}
	// same frame damages true
	// wider box damages {0 0 30 10}
	// patched transform damages {0 0 35 10}
}

// Damage is a few rectangles in CSS px; a backend asks for device pixels.
func ExampleDamageRegion() {
	var d onerender.DamageRegion
	d.Add(onerender.Rect{X: 1.5, Y: 2, W: 10, H: 4})
	d.Add(onerender.Rect{X: 100, Y: 100, W: 5, H: 5})
	fmt.Println(d.Len(), d.Bounds())
	fmt.Println(d.Rectangle(2))
	// Output:
	// 2 {1.5 2 103.5 103}
	// (3,4)-(210,210)
}

// Timing functions parse from their CSS text and map progress to progress.
func ExampleParseEasing() {
	e, ok := onerender.ParseEasing("steps(4, jump-end)")
	fmt.Println(ok, e.At(0.3, false), e.At(0.6, false))
	_, ok = onerender.ParseEasing("cubic-bezier(2, 0, 1, 1)")
	fmt.Println(ok)
	// Output:
	// true 0.25 0.5
	// false
}

// A Declaration is an ordered list of CSS properties for the Builder.
func ExampleDeclaration() {
	var d onerender.Declaration
	d.Set("display", "flex")
	d.SetPx("width", 120)
	fmt.Println(d.TrySet("width", "wide")) // rejected: the old value stays
	d.Set("color", "red")
	d.Remove("display")
	fmt.Println(d.String())
	// Output:
	// false
	// width:120px;color:red
}

// Paint fills a display list from the laid-out page.
func ExamplePage_Paint() {
	page := examplePage(`<body style="margin:0"><div style="width:30px;height:20px;background:#09f;border:2px solid #000"></div>`, 100, 50)
	var l onerender.DisplayList
	if err := page.Paint(&l, onerender.PaintOptions{}); err != nil {
		panic(err)
	}
	for _, it := range l.Items() {
		if it.Kind.IsPop() || it.Kind == onerender.ItemFillRect && it.Rect.W == 100 {
			continue
		}
		fmt.Println(it.Kind, it.Rect)
	}
	// Output:
	// FillRect {0 0 34 24}
	// Border {0 0 34 24}
}

// Focus moves along the tab order; focusing fires the DOM events.
func ExamplePage_Focus() {
	page := examplePage(`<body><input id=a><button id=b>Go</button><input id=c disabled><a id=d href="#x">link</a>`, 300, 100)
	var order []string
	for _, n := range page.TabOrder() {
		id, _ := page.Tree().Attr(n, "id")
		order = append(order, id)
	}
	fmt.Println(order)
	page.AddEventListener(exampleNode(page, "b"), onerender.EventFocus, func(*onerender.Event) { fmt.Println("b focused") }, onerender.ListenerOptions{})
	fmt.Println(page.Focus(exampleNode(page, "b"), onerender.FocusOptions{}), page.Focus(exampleNode(page, "c"), onerender.FocusOptions{}))
	// Output:
	// [a b d]
	// b focused
	// true false
}

// Cut moves the selected text of a text control to the host's clipboard and
// Paste inserts it again where the caret is.
func ExamplePage_Cut() {
	page := examplePage(`<body><input id=i value="one two">`, 300, 60)
	clip := &clipboard{}
	page.SetClipboard(clip)
	id := exampleNode(page, "i")
	page.Focus(id, onerender.FocusOptions{})
	page.SelectAll()
	fmt.Println(page.Cut(), clip.s)
	st, _ := page.State(id)
	fmt.Printf("%q\n", st.Value)
	fmt.Println(page.Paste())
	st, _ = page.State(id)
	fmt.Printf("%q\n", st.Value)
	// Output:
	// true one two
	// ""
	// true
	// "one two"
}

// Advance moves the host clock: here a transition starts when the pointer
// enters the box, runs for 100 ms and ends, with nothing but the clock moving.
func ExamplePage_Advance() {
	doc, _ := onehtml.ParseBytes([]byte(`<style>
 #a { width: 10px; height: 10px; background: red; transition: transform 100ms linear }
 #a:hover { transform: translateX(20px) }
</style><div id=a></div>`))
	page := onerender.NewPage(onerender.Options{Width: 50, Height: 50})
	_ = page.LoadDocument(doc)
	page.Layout()
	a := exampleNode(page, "a")
	page.Pointer(onerender.PointerInput{Action: onerender.PointerMove, X: 12, Y: 12})
	for _, dt := range []float64{50, 50, 50} {
		page.Advance(dt)
		v, _ := page.ResolvedValue(a, "", "transform")
		fmt.Println(page.Time(), v, page.Animating())
	}
	// Output:
	// 50 matrix(1, 0, 0, 1, 10, 0) true
	// 100 matrix(1, 0, 0, 1, 20, 0) false
	// 150 matrix(1, 0, 0, 1, 20, 0) false
}

// AddFace registers a font file under chosen properties, which an
// @font-face rule would otherwise give.
func ExampleFonts_AddFace() {
	data, err := os.ReadFile("testdata/fonts/LiberationSans-Regular.ttf")
	if err != nil {
		panic(err)
	}
	var f onerender.Fonts
	err = f.AddFace(data, onerender.FaceOptions{Family: "Body", Weight: 450})
	fmt.Println(err)
	page := onerender.NewPage(onerender.Options{Width: 300, Height: 50, Fonts: &f})
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0"><span id=s style="font:20px Body">hello</span>`))
	_ = page.LoadDocument(doc)
	r, _ := page.BoundingClientRect(exampleNode(page, "s"))
	fmt.Println(r.W > 40, r.H)
	// Output:
	// <nil>
	// true 22
}

// The face of a glyph run has a key that is the same in every process, for
// a glyph atlas to key on.
func ExampleFaceKey() {
	page := examplePage(`<body style="font:16px Liberation Sans">Hi`, 100, 40)
	var l onerender.DisplayList
	_ = page.Paint(&l, onerender.PaintOptions{})
	for i, it := range l.All() {
		if it.Kind == onerender.ItemGlyphRun {
			run := l.RunOf(i)
			fmt.Println(run.Face.Family, onerender.FaceKey(run.Face) != 0)
		}
	}
	// Output: liberation sans true
}

// A fill that a border covers can stop short of its edge when it is drawn, so
// the border's anti-aliased fringe shows no background; the item keeps the
// box's own rectangle.
func ExampleDisplayList_FillRoundedRectBleed() {
	var l onerender.DisplayList
	green := onerender.SolidPaint(onerender.Color{G: 1, A: 1})
	r := onerender.Rect{W: 40, H: 40}
	if err := l.FillRoundedRectBleed(onerender.MakeItemID(1, 1, 0), r, onerender.Radii{8, 8, 8, 8, 8, 8, 8, 8}, 1, green); err != nil {
		fmt.Println(err)
	}
	it := l.Items()[0]
	fmt.Println(it.Kind, it.Rect, it.Bleed)
	// Output: FillRoundedRect {0 0 40 40} 1
}

// A host that draws glyph runs itself asks the run face for colour layers
// and the outline font; an ordinary text face has no layers and draws its
// outlines from the font file.
func ExampleFontFace_ColorLayers() {
	page := examplePage(`<body style="font:16px Liberation Sans">Hi`, 100, 40)
	var l onerender.DisplayList
	_ = page.Paint(&l, onerender.PaintOptions{})
	for i, it := range l.All() {
		if it.Kind == onerender.ItemGlyphRun {
			run := l.RunOf(i)
			ids, _, _, _ := l.GlyphsOf(i)
			_, ok := run.Face.PaletteColor(0)
			fmt.Println(run.Face.ColorLayers(ids[0]) == nil, ok, run.Face.OutlineFont() != nil)
		}
	}
	// Output: true false true
}
