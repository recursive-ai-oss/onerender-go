package onerender

import (
	"math"
	"testing"
)

// pendingPage shows images in the ways that matter to their layout while the
// pictures are on their way.
const pendingPage = `<!DOCTYPE html><style>body{font:16px sans-serif;margin:8px}div{margin:2px 0}</style><div id="rowa">[<img id="a" src=hold-a.png >]</div><div id="rowb">[<img id="b" src=hold-b.png alt="Alt text here">]</div><div id="rowc">[<img id="c" src=hold-c.png width="100" height="50">]</div><div id="rowd">[<img id="d" src=hold-d.png width="100">]</div><div id="rowe">[<img id="e" src=hold-e.png height="50">]</div><div id="rowf">[<img id="f" src=hold-f.png width="100" height="50" alt="x y">]</div><div id="rowg">[<img id="g" src=hold-g.png alt="Alt" width="100">]</div><div id="rowg2">[<img id="g2" src=hold-g2.png alt="Alt" height="50">]</div><div id="rowh">[<img id="h" src=hold-h.png style="width:100px">]</div><div id="rowi">[<img id="i" src=hold-i.png style="width:100px;height:40px">]</div><div id="rowj">[<img id="j" src=hold-j.png width="200" height="100" style="width:50%;height:auto">]</div><div id="rowk">[<img id="k" src=hold-k.png alt="">]</div><div id="rowk2">[<img id="k2" src=hold-k2.png alt="" width="60" height="30">]</div><div id="rowm">[<img id="m" src=hold-m.png style="display:block" alt="block alt">]</div><div id="rown">[<img id="n" src=hold-n.png style="aspect-ratio:2/1;width:80px">]</div><div id="rowo">[<img id="o" src=hold-o.png style="border:3px solid red;padding:2px" alt="bordered">]</div><div id="rowo2">[<img id="o2" src=hold-o2.png style="border:3px solid red;padding:2px">]</div><div id="rowp">[<img id="p" src=hold-p.png width="10" height="10" alt="a long alternative text">]</div><div id="rowq">[<img id="q" src=hold-q.png style="display:block" width="100" height="50" alt="blk">]</div><div style="display:flex" id="flex">[<img id="fx" src="hold-fx.png" alt="flexed">]</div><ul style="list-style-image:url(hold-li.png)"><li id="li">item</li></ul><style>#gen::before{content:url(hold-gen.png)}</style><div id="gen">gen</div><div id="pic">[<picture><source srcset="hold-pic.png"><img id="picimg" width="30" alt="pc"></picture>]</div>`

// pendingRects are the border boxes of the page's elements as Chrome 156 lays
// them out while every picture is still loading, in a 600 px viewport.
var pendingRects = []struct {
	id string
	r  Rect
}{
	{"rowa", Rect{8, 8, 584, 18}},
	{"a", Rect{12.45, 22, 0, 0}},
	{"rowb", Rect{8, 28, 584, 18}},
	{"b", Rect{12.45, 42, 0, 0}},
	{"rowc", Rect{8, 48, 584, 54}},
	{"c", Rect{12.45, 48, 100, 50}},
	{"rowd", Rect{8, 104, 584, 18}},
	{"d", Rect{12.45, 118, 100, 0}},
	{"rowe", Rect{8, 124, 584, 54}},
	{"e", Rect{12.45, 124, 0, 50}},
	{"rowf", Rect{8, 180, 584, 54}},
	{"f", Rect{12.45, 180, 100, 50}},
	{"rowg", Rect{8, 236, 584, 18}},
	{"g", Rect{12.45, 250, 100, 0}},
	{"rowg2", Rect{8, 256, 584, 54}},
	{"g2", Rect{12.45, 256, 0, 50}},
	{"rowh", Rect{8, 312, 584, 18}},
	{"h", Rect{12.45, 326, 100, 0}},
	{"rowi", Rect{8, 332, 584, 44}},
	{"i", Rect{12.45, 332, 100, 40}},
	{"rowj", Rect{8, 378, 584, 150}},
	{"j", Rect{12.45, 378, 292, 146}},
	{"rowk", Rect{8, 530, 584, 18}},
	{"k", Rect{12.45, 544, 0, 0}},
	{"rowk2", Rect{8, 550, 584, 34}},
	{"k2", Rect{12.45, 550, 60, 30}},
	{"rowm", Rect{8, 586, 584, 36}},
	{"m", Rect{8, 604, 0, 0}},
	{"rown", Rect{8, 624, 584, 44}},
	{"n", Rect{12.45, 624, 80, 40}},
	{"rowo", Rect{8, 670, 584, 18}},
	{"o", Rect{12.45, 674, 10, 10}},
	{"rowo2", Rect{8, 690, 584, 18}},
	{"o2", Rect{12.45, 694, 10, 10}},
	{"rowp", Rect{8, 710, 584, 18}},
	{"p", Rect{12.45, 714, 10, 10}},
	{"rowq", Rect{8, 730, 584, 86}},
	{"q", Rect{8, 748, 100, 50}},
	{"flex", Rect{8, 818, 584, 18}},
	{"fx", Rect{12.45, 818, 0, 18}},
	{"li", Rect{48, 852, 544, 18}},
	{"pic", Rect{8, 906, 584, 18}},
	{"picimg", Rect{12.45, 920, 30, 0}},
}

func pendingPageOptions(tb testing.TB, late bool) Options {
	return Options{Width: 600, Height: 900, Fonts: loadTestFonts(tb), BaseURL: "http://kit.invalid/", Scripting: true,
		Resources: func(string) ([]byte, bool) { return nil, false },
		Pending:   func(string) bool { return late },
	}
}

func TestPendingImageLayout(t *testing.T) {
	p := NewPage(pendingPageOptions(t, true))
	if err := p.LoadDocument(parseHTML(t, pendingPage)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	for _, w := range pendingRects {
		got, ok := p.BoundingClientRect(byID(t, p, w.id))
		if !ok || !closeRect(got, w.r, 0.6) {
			t.Errorf("%s: %v %v, want %v", w.id, got, ok, w.r)
		}
	}
	// Nothing of a pending picture is drawn: no frame, icon or text of its own.
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := range l.Items() {
		if l.ImageOf(i) != nil {
			t.Errorf("an image item: %+v", l.Items()[i])
		}
	}
	if d := p.Diagnostics(); len(d) != 0 {
		t.Errorf("diagnostics %v", d)
	}
}

func closeRect(a, b Rect, tol float64) bool {
	return math.Abs(a.X-b.X) <= tol && math.Abs(a.Y-b.Y) <= tol && math.Abs(a.W-b.W) <= tol && math.Abs(a.H-b.H) <= tol
}
