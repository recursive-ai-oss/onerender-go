package onerender

import (
	"fmt"
	"testing"

	"recursiveai.org/go/onehtml"
)

const changePage = `<style>
body{margin:0}
#h{width:100px;height:40px;background:#ccc}
#h:hover{background:#c00}
#tall{height:3000px}
@keyframes slide{from{transform:translateX(0)}to{transform:translateX(200px)}}
#m{position:absolute;left:150px;top:10px;width:30px;height:30px;background:#00c;animation:slide 1s linear forwards}
</style><body><div id=h>hover</div><div id=tall></div><div id=m></div></body>`

// A host loop decides what to redo from the Change the calls return.
func TestChangeReports(t *testing.T) {
	p := newTestPage(t, changePage, 400, 300)
	p.Layout()
	l := paintList(t, p)
	_ = l
	check := func(what string, got, want Change) {
		t.Helper()
		if got != want {
			t.Errorf("%s: change %v, want %v", what, got, want)
		}
	}
	check("pointer in", p.Pointer(PointerInput{Action: PointerMove, X: 10, Y: 10}), ChangeRelayout)
	p.Layout()
	check("pointer moves inside the element", p.Pointer(PointerInput{Action: PointerMove, X: 12, Y: 12}), ChangeNone)
	check("pointer out", p.Pointer(PointerInput{Action: PointerMove, X: 300, Y: 200}), ChangeRelayout)
	p.Layout()
	check("wheel", p.Wheel(WheelInput{X: 300, Y: 200, DY: 40}), ChangeRepaint)
	check("wheel at the end", func() Change {
		p.Wheel(WheelInput{X: 300, Y: 200, DY: 100000})
		p.Layout()
		return p.Wheel(WheelInput{X: 300, Y: 200, DY: 40})
	}(), ChangeNone)
	p.Paint(l, PaintOptions{})
	check("advance without time", p.Advance(0), ChangeNone)
	got := p.Advance(100)
	if got != ChangePatch && got != ChangeRelayout {
		t.Errorf("advance with an animation: change %v, want patch", got)
	}
	if got == ChangePatch {
		if p.PatchAnimations(l, nil) {
			t.Error("the patch needed a paint")
		}
		check("advance after the patch", p.Advance(0), ChangeNone)
	}
}

func TestChangeFromUpdateAndFlush(t *testing.T) {
	doc := parseHTML(t, `<body><p id=a style="color:red">hi</p><p>there</p>`)
	p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	ed := doc.Edit()
	cs := ed.Commit()
	if c, err := p.Update(cs.New, cs); err != nil || c != ChangeNone {
		t.Errorf("empty edit: %v, %v", c, err)
	}
	doc = cs.New
	ed = doc.Edit()
	a := p.DOMNode(byID(t, p, "a"))
	if err := ed.SetAttribute(a, "style", "color:blue;margin-top:30px"); err != nil {
		t.Fatal(err)
	}
	cs2 := ed.Commit()
	if c, err := p.Update(cs2.New, cs2); err != nil || c != ChangeRelayout {
		t.Errorf("style edit: %v, %v", c, err)
	}

	b := NewBuilder(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
	root, _ := b.AddRoot("div")
	if c, err := b.Flush(); err != nil || c != ChangeRelayout {
		t.Errorf("first flush: %v, %v", c, err)
	}
	if c, err := b.Flush(); err != nil || c != ChangeNone {
		t.Errorf("flush with nothing queued: %v, %v", c, err)
	}
	_, _ = b.AddText(root, "x")
	if c, _ := b.Flush(); c != ChangeRelayout {
		t.Errorf("flush after an edit: %v", c)
	}
}

// A frame loop paints only when an input changed what shows.
func ExampleChange() {
	p := NewPage(Options{Width: 300, Height: 200})
	doc, _ := onehtml.ParseBytes([]byte(`<style>b{display:block;height:20px}b:hover{background:red}</style><body><b></b>`))
	_ = p.LoadDocument(doc)
	for _, y := range []float64{10, 11, 150} {
		c := p.Pointer(PointerInput{Action: PointerMove, X: 20, Y: y})
		fmt.Println(y, c)
		p.Layout()
	}
	// Output:
	// 10 relayout
	// 11 none
	// 150 relayout
}
