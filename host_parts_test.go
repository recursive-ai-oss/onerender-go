package onerender

import (
	"math"
	"testing"

	"recursiveai.org/go/onehtml"
)

func partsPage(t *testing.T, html string, o Options) *Page {
	t.Helper()
	if o.Width == 0 {
		o.Width, o.Height = 600, 400
	}
	o.Fonts = loadTestFonts(t)
	p := NewPage(o)
	doc, err := onehtml.ParseBytes([]byte(`<!DOCTYPE html><style>body{margin:0;font:16px/20px "Liberation Sans"}</style>` + html))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	return p
}

func wantPartRect(t *testing.T, p *Page, id string, x, y, w, h float64) {
	t.Helper()
	p.Layout()
	r, ok := p.BoundingClientRect(byID(t, p, id))
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.6 }
	if !ok || !near(r.X, x) || !near(r.Y, y) || !near(r.W, w) || !near(r.H, h) {
		t.Errorf("%s: %v, want {%v %v %v %v}", id, r, x, y, w, h)
	}
}

// A child of full width in a float as wide as its text does not wrap the text.
func TestFullShareOfShrunkWidthDoesNotWrap(t *testing.T) {
	p := partsPage(t, `<div style="float:left;font-size:15px"><div id=a style="width:100%">some words that set the width</div></div>`, Options{})
	r, _ := p.BoundingClientRect(byID(t, p, "a"))
	if r.H != 20 {
		t.Errorf("height %v, want one line of 20", r.H)
	}
}

// A positioned box between table parts takes a column or row of its own.
func TestPositionedBoxAmongTableParts(t *testing.T) {
	p := partsPage(t, `<style>.c{display:table-cell;width:50px;height:20px}.a{position:absolute;width:10px;height:10px}</style>
<div id=t style="display:table;border-spacing:4px"><div style="display:table-row"><div class=c></div><div class=a id=in></div><div class=c id=next></div></div><div class=a id=after></div></div>`, Options{})
	wantPartRect(t, p, "t", 0, 0, 116, 32)
	wantPartRect(t, p, "in", 58, 4, 10, 10)
	wantPartRect(t, p, "next", 62, 4, 50, 20)
	wantPartRect(t, p, "after", 4, 28, 10, 10)
}

// A fraction of a pixel that rounds away asks for no scroll bar.
func TestFractionOfAPixelBringsNoBar(t *testing.T) {
	p := partsPage(t, `<style>.s{overflow:auto;width:100px;height:50px}</style>
<div class=s><div id=a style="height:50.4px"></div></div><div class=s><div id=b style="height:51px"></div></div>`, Options{Scrollbars: ScrollbarsClassic})
	wantPartRect(t, p, "a", 0, 0, 100, 50.4)
	wantPartRect(t, p, "b", 0, 50, 85, 51)
}

// Viewport units leave out a scroll bar the root always shows, and follow
// the root when it stops showing one.
func TestViewportUnitsLeaveOutRootBar(t *testing.T) {
	p := partsPage(t, `<html class=on><body><style>.on{overflow-y:scroll}@media (width: 600px){#a{height:10px}}</style><div id=a style="width:100vw"></div>`, Options{Scrollbars: ScrollbarsClassic})
	wantPartRect(t, p, "a", 0, 0, 585, 10)
	doc := p.Document()
	ed := doc.Edit()
	if err := ed.RemoveAttribute(doc.DocumentElement(), "class"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	wantPartRect(t, p, "a", 0, 0, 600, 10)
}

// A check box and a radio button take no padding or border, an input button
// keeps the normal line height, and a select without its native face takes
// the author's.
func TestNativeControlBoxes(t *testing.T) {
	p := partsPage(t, `<style>input[type=checkbox]{padding:8px;border:5px solid;margin:0}#b{line-height:40px;display:block}#s{appearance:none;line-height:40px;display:block}</style>
<div style="height:20px"><input type=checkbox id=c></div><input type=button id=b value=go><select id=s><option>one</option></select>`, Options{})
	r, _ := p.BoundingClientRect(byID(t, p, "c"))
	if r.W != 13 || r.H != 13 {
		t.Errorf("check box %v", r)
	}
	if r, _ := p.BoundingClientRect(byID(t, p, "b")); r.H != 21 {
		t.Errorf("input button height %v, want 21", r.H)
	}
	if r, _ := p.BoundingClientRect(byID(t, p, "s")); r.H != 42 {
		t.Errorf("select height %v, want 42", r.H)
	}
}

// readsPseudo skips a test that needs a pseudo-element the style engine of
// this build does not read.
func readsPseudo(t *testing.T, name string) {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(`<style>::` + name + `{width:1px}</style><p>`))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Style().PseudoStyle(doc.DocumentElement(), name) == nil {
		t.Skipf("the style engine does not read ::%s yet", name)
	}
}

func TestStyledColorSwatch(t *testing.T) {
	readsPseudo(t, ControlPartColorSwatch)
	p := partsPage(t, `<style>input{display:block;width:80px;height:auto;margin:6px}#a::-webkit-color-swatch-wrapper{padding:10px}
#a::-webkit-color-swatch{height:30px;border:3px solid #000;border-radius:8px}</style><input type=color id=a value="#336699">`, Options{Width: 200, Height: 200})
	wantPartRect(t, p, "a", 6, 6, 80, 60)
	got, ok := p.ControlPart(byID(t, p, "a"), ControlPartColorSwatch)
	if want := (Rect{19, 18, 54, 36}); !ok || got != want {
		t.Errorf("swatch %v, want %v", got, want)
	}
}

func TestStyledScrollbars(t *testing.T) {
	readsPseudo(t, "-webkit-scrollbar")
	p := partsPage(t, `<style>.s{width:120px;height:80px;overflow:auto}.s>div{height:200px}.w::-webkit-scrollbar{width:24px}.w::-webkit-scrollbar-thumb{background:#357}
.n::-webkit-scrollbar{display:none}</style><div class="s w" id=a><div id=ai></div></div><div class=s id=b><div id=bi></div></div>`, Options{Scrollbars: ScrollbarsClassic})
	wantPartRect(t, p, "ai", 0, 0, 96, 200)
	wantPartRect(t, p, "bi", 0, 80, 105, 200)
	if !p.IsOverScrollbar(98, 10) || p.IsOverScrollbar(94, 10) {
		t.Error("the bar is not where it is drawn")
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for i := range l.Len() {
		if r := l.Items()[i].Rect; r == (Rect{96, 0, 24, 32}) {
			found = true
		}
	}
	if !found {
		t.Error("no thumb of 24 by 32 at the top of the bar")
	}
	// A class that only styles the bar changes the layout.
	doc := p.Document()
	n := p.DOMNode(byID(t, p, "b"))
	ed := doc.Edit()
	if err := ed.SetAttribute(n, "class", "s n"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	wantPartRect(t, p, "bi", 0, 80, 120, 200)
}

func TestRegisterProperties(t *testing.T) {
	p := partsPage(t, `<div id=a style="width:var(--w);height:10px"></div>`, Options{})
	gap := onehtml.PropertyRegistration{Name: "--w", Syntax: "<length>", InitialValue: "40px"}
	if err := p.RegisterProperties([]onehtml.PropertyRegistration{gap}); err != nil {
		t.Fatal(err)
	}
	wantPartRect(t, p, "a", 0, 0, 40, 10)
	for _, bad := range [][]onehtml.PropertyRegistration{
		{{Name: "w"}},
		{{Name: "--x", Syntax: "<length>"}},
		{{Name: "--x", Syntax: "<length>", InitialValue: "red"}},
		{{Name: "--x"}, {Name: "--x"}},
		{{Name: "--x", InitialValue: "a} body{display:none"}},
	} {
		if p.RegisterProperties(bad) == nil {
			t.Errorf("%+v was taken", bad)
		}
	}
	wantPartRect(t, p, "a", 0, 0, 40, 10)
	if err := p.RegisterProperties(nil); err != nil {
		t.Fatal(err)
	}
	wantPartRect(t, p, "a", 0, 0, 600, 10)
}

func TestScriptingMediaFollowsTheHost(t *testing.T) {
	p := partsPage(t, `<style>#a{width:10px;height:10px}@media (scripting: enabled){#a{width:20px}}</style><div id=a></div><style>@property --w{syntax:"<length>";inherits:false;initial-value:1px}#b{width:var(--w);height:10px}</style><div id=b></div>`, Options{})
	wantPartRect(t, p, "a", 0, 0, 10, 10)
	p.SetScripting(true)
	wantPartRect(t, p, "a", 0, 0, 20, 10)
	p.SetScripting(false)
	wantPartRect(t, p, "a", 0, 0, 10, 10)
	if err := p.RegisterProperties([]onehtml.PropertyRegistration{{Name: "--w", Syntax: "<length>", InitialValue: "40px"}}); err != nil {
		t.Fatal(err)
	}
	wantPartRect(t, p, "b", 0, 10, 40, 10)
}
