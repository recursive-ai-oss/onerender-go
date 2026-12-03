package onerender_test

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

type clipboard struct{ s string }

func (c *clipboard) ReadText() string   { return c.s }
func (c *clipboard) WriteText(s string) { c.s = s }

// exampleFonts holds the Liberation Sans face the examples shape text with.
func exampleFonts() *onerender.Fonts {
	fonts := &onerender.Fonts{}
	for _, n := range []string{"LiberationSans-Regular", "LiberationSans-Bold"} {
		data, err := os.ReadFile("testdata/fonts/" + n + ".ttf")
		if err != nil {
			panic(err)
		}
		_, _ = fonts.Add(data)
	}
	return fonts
}

func examplePage(html string, w, h float64) *onerender.Page {
	fonts := exampleFonts()
	doc, _ := onehtml.ParseBytes([]byte(html))
	page := onerender.NewPage(onerender.Options{Width: w, Height: h, Fonts: fonts})
	_ = page.LoadDocument(doc)
	page.Layout()
	return page
}

func exampleNode(page *onerender.Page, id string) onerender.NodeID {
	t := page.Tree()
	for n := onerender.NodeID(1); int(n) < t.Len(); n++ {
		if v, ok := t.Attr(n, "id"); ok && v == id {
			return n
		}
	}
	return onerender.NoNode
}

// Dragging across page text selects it; the selected text and a copy through
// the clipboard follow what a browser gives.
func ExamplePage_SelectedText() {
	page := examplePage(`<body style="margin:0;font:16px Liberation Sans"><p style="margin:0">First line</p><p style="margin:0">Second line</p>`, 300, 100)
	page.Pointer(onerender.PointerInput{Action: onerender.PointerDown, X: 1, Y: 8})
	page.Pointer(onerender.PointerInput{Action: onerender.PointerMove, X: 250, Y: 24})
	page.Pointer(onerender.PointerInput{Action: onerender.PointerUp, X: 250, Y: 24})
	fmt.Printf("%q\n", page.SelectedText())
	clip := &clipboard{}
	page.SetClipboard(clip)
	page.Copy()
	fmt.Printf("%q\n", clip.s)
	// Output:
	// "First line\n\nSecond line"
	// "First line\n\nSecond line"
}

// SelectAll with no text control focused selects the document's text.
func ExamplePage_SelectAll() {
	page := examplePage(`<body style="margin:0;font:16px Liberation Sans">one <b>two</b><br>three<div style="user-select:none">hidden</div>`, 300, 100)
	page.SelectAll()
	fmt.Printf("%q\n", page.SelectedText())
	// Output:
	// "one two\nthree"
}

// An image source answers an address with a size and a handle of the host's
// own; the display list carries the handle and no pixels are needed.
func ExampleOptions_imageSource() {
	page := onerender.NewPage(onerender.Options{Width: 100, Height: 100,
		ImageSource: func(address string) (onerender.ImageInfo, bool) {
			return onerender.ImageInfo{Width: 32, Height: 16, Handle: 42}, address == "tex:logo"
		}})
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0"><img src="tex:logo">`))
	_ = page.LoadDocument(doc)
	list := onerender.NewDisplayList()
	_ = page.Paint(list, onerender.PaintOptions{})
	for i := 0; i < list.Len(); i++ {
		if list.Item(i).Kind == onerender.ItemImage {
			fmt.Println(list.Item(i).Rect.W, list.Item(i).Rect.H, list.ImageOf(i).Host)
		}
	}
	// Output: 32 16 42
}

// Pixels the host holds are served to the rasterizer through the page.
func ExampleImageInfo() {
	px := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	px.SetNRGBA(0, 0, color.NRGBA{R: 9, G: 8, B: 7, A: 255})
	page := onerender.NewPage(onerender.Options{Width: 50, Height: 50,
		ImageSource: func(string) (onerender.ImageInfo, bool) { return onerender.ImageInfo{Pixels: px}, true }})
	doc, _ := onehtml.ParseBytes([]byte(`<img src="any">`))
	_ = page.LoadDocument(doc)
	list := onerender.NewDisplayList()
	_ = page.Paint(list, onerender.PaintOptions{})
	for i := 0; i < list.Len(); i++ {
		if list.Item(i).Kind == onerender.ItemImage {
			w, h, rgba, _ := page.ImagePixels(list.ImageOf(i).Image)
			fmt.Println(w, h, rgba)
		}
	}
	// Output: 1 1 [9 8 7 255]
}

type installed struct{}

func (installed) Family(name string) [][]byte {
	fmt.Println("family asked:", name)
	return nil
}

func (installed) Fallback(r rune) []byte {
	fmt.Printf("fallback asked: %U\n", r)
	return nil
}

// A system font provider is asked for a family only when nothing registered
// has the name (Arial is only an alias of a default family, so a machine that
// has the real font gets asked), and for a character only when no face covers it.
func ExampleFonts_SetSystemFonts() {
	fonts := exampleFonts()
	fonts.SetSystemFonts(installed{})
	doc, _ := onehtml.ParseBytes([]byte("<meta charset=utf-8><body style=\"font:16px 'Fancy Sans', Arial\">text \u4e00 text</body>"))
	page := onerender.NewPage(onerender.Options{Width: 200, Height: 50, Fonts: fonts})
	_ = page.LoadDocument(doc)
	page.Layout()
	// Output:
	// family asked: fancy sans
	// family asked: arial
	// fallback asked: U+4E00
}

// HitTest answers the element under a point, the point in the element's own
// box and the text position.
func ExamplePage_HitTest() {
	page := examplePage(`<body style="margin:0;font:16px Liberation Sans"><div id=d style="margin-left:20px;padding:4px;width:100px">Hello</div>`, 300, 100)
	h, _ := page.HitTest(30, 10)
	fmt.Println(h.Element == exampleNode(page, "d"), h.LocalX, h.LocalY, h.IsText, h.TextOffset)
	// Output: true 10 10 true 1
}

// The editing commands act on the focused text control as the shortcuts do.
func ExamplePage_Undo() {
	page := examplePage(`<body><input id=i value="draft">`, 300, 60)
	id := exampleNode(page, "i")
	page.Focus(id, onerender.FocusOptions{})
	page.SelectAll()
	page.InsertText("final")
	st, _ := page.State(id)
	fmt.Println(st.Value)
	page.Undo()
	st, _ = page.State(id)
	fmt.Println(st.Value)
	page.Redo()
	st, _ = page.State(id)
	fmt.Println(st.Value)
	// Output:
	// final
	// draft
	// final
}

// An input method's composition has a target range and a rectangle for its
// candidate window.
func ExamplePage_Composition() {
	page := examplePage(`<body><input id=i value="ab">`, 300, 60)
	page.Focus(exampleNode(page, "i"), onerender.FocusOptions{})
	page.CompositionUpdate("ni", 2)
	c, _ := page.Composition()
	_, hasRect := page.CompositionRect()
	fmt.Println(page.Composing(), c.Start, c.End, c.Text, hasRect)
	// Output: true 0 2 ni true
}

// The host sleeps until the caret next toggles.
func ExamplePage_NextCaretBlinkTime() {
	page := examplePage(`<body><input id=i>`, 300, 60)
	page.SetTime(100)
	page.Focus(exampleNode(page, "i"), onerender.FocusOptions{})
	fmt.Println(page.NextCaretBlinkTime(100), page.NextCaretBlinkTime(600))
	page.Blur()
	fmt.Println(math.IsInf(page.NextCaretBlinkTime(0), 1))
	// Output:
	// 600 1100
	// true
}

// HasListeners lets a host skip building events nobody hears.
func ExamplePage_HasListeners() {
	page := examplePage(`<body><p id=p>x`, 100, 100)
	p := exampleNode(page, "p")
	fmt.Println(page.HasListeners(p, "click"))
	page.AddEventListener(p, "click", func(*onerender.Event) {}, onerender.ListenerOptions{})
	fmt.Println(page.HasListeners(p, "click"))
	// Output:
	// false
	// true
}

// Viewport sizes and device pixel ratios are clamped to the maximums.
func ExamplePage_Resize_clamps() {
	page := onerender.NewPage(onerender.Options{})
	page.Resize(math.Inf(1), 600, 400)
	w, h := page.Viewport()
	fmt.Println(w == onerender.MaxViewport, h, page.DevicePixelRatio() == onerender.MaxDevicePixelRatio)
	// Output: true 600 true
}
