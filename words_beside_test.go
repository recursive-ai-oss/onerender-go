package onerender

import "testing"

func doubleClickAt(p *Page, x, y float64) {
	p.Advance(2000)
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y, ClickCount: 2})
	p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y, ClickCount: 2})
}

// What Chrome selects for a double click beside or outside text.
func TestDoubleClickBesideText(t *testing.T) {
	const head = `<body style="margin:40px 20px;font:16px/20px Liberation Sans;width:300px">`
	// Each point is a text to find, and an offset from the left and top of its
	// first rectangle; dx 1000 is far right of the line.
	type click struct {
		at     string
		dx, dy float64
		want   string
	}
	for _, c := range []struct {
		name, body string
		clicks     []click
	}{
		{"one line", `<div>person0@example.com</div>`, []click{
			{"person0", -10, 8, "person0"}, {"person0", 1000, 8, "com"}, {"person0", 100, -30, "person0"},
			{"person0", 0, 60, "com"}, {"person0", 100, 35, "com"},
		}},
		{"final stop", `<div>the end.</div>`, []click{{"the", 1000, 8, "."}, {"the", 0, 60, "."}}},
		{"preserved spaces", `<div style="white-space:pre-wrap">last word   </div>`, []click{{"last", 1000, 8, "   "}, {"last", 0, 60, "   "}}},
		{"wrap", `<div style="width:100px">alpha beta gamma delta</div>`, []click{
			{"alpha", 1000, 8, "beta"}, {"alpha", -10, 28, "gamma"}, {"alpha", 1000, 28, "delta"},
		}},
		{"wrap between elements", `<div style="width:90px">alpha <b>beta </b><i>gamma</i></div>`, []click{{"alpha", 1000, 8, "beta"}}},
		{"preserved newline", "<pre style='font:inherit;margin:0'>one two\nthree</pre>", []click{{"one", 1000, 8, "\n"}, {"one", 1000, 28, "three"}}},
		{"br", `<div>one two<br>three</div>`, []click{{"one", 1000, 8, "\n"}}},
		{"last br", `<div>one two<br></div>`, []click{{"one", 1000, 8, "two"}}},
		{"blocks", `<div>row one</div><div>row two</div>`, []click{
			{"row one", 1000, 8, "\n"}, {"row two", 1000, 8, "two"}, {"row two", 0, 60, "two"}, {"row one", 20, -30, "row"},
		}},
		{"trailing white space", "<div>\n  person0@example.com\n</div><p>next</p>", []click{{"person0", 1000, 8, "\n"}, {"person0", -10, 8, "person0"}}},
		{"button next", `<div>row one</div><button>x</button>`, []click{{"row one", 1000, 8, ""}}},
		{"nothing shown next", `<div>row one</div><div></div><div style="display:none">gone</div><div style="user-select:none">no</div>`, []click{{"row one", 1000, 8, "one"}}},
		{"list", `<ul><li>item one</li><li>item two</li></ul>`, []click{{"item one", 1000, 8, "\n"}, {"item two", 1000, 8, "two"}}},
		{"flex rows", `<div style="display:flex"><span>x y</span></div><div style="display:flex"><span>z</span></div>`, []click{{"x y", 1000, 8, "\n"}, {"z", 1000, 8, "z"}}},
		{"table with nothing after", `<table><tr><td>cell one</td><td>cell two</td></tr></table>`, []click{{"cell one", 1000, 8, "two"}}},
		{"beside a table's first row", `<table><tr><td>cell one</td></tr><tr><td>cell two</td></tr></table>`, []click{{"cell one", 1000, 8, "two"}}},
		{"table followed", `<table><tr><td>cell one</td><td>cell two</td></tr></table><p>next</p>`, []click{{"cell one", 1000, 8, "\n"}}},
		{"host", `<div contenteditable>person0@example.com</div>`, []click{{"person0", 250, 8, "com"}}},
	} {
		p := newTestPage(t, head+c.body, 400, 300)
		for _, k := range c.clicks {
			r := p.TextRects(textNodeWith(t, p, k.at))[0]
			x, y := r.X+k.dx, r.Y+k.dy
			if k.dx == 1000 {
				x = 315
			}
			p.ClearSelection()
			doubleClickAt(p, x, y)
			if got := p.SelectedText(); got != k.want {
				t.Errorf("%s: at %q%+g%+g selected %q, want %q", c.name, k.at, k.dx, k.dy, got, k.want)
			}
		}
	}
}

func TestDoubleClickBesideFieldText(t *testing.T) {
	const font = `font:16px/20px Liberation Sans;margin:0;border:0;padding:0`
	p := newTestPage(t, `<body style="margin:0"><input id=i style="`+font+`;width:300px" value="person0@example.com">`+
		`<textarea id=a style="`+font+`;display:block;width:90px;height:100px">alpha beta gamma`+"\n"+`last one</textarea>`, 400, 300)
	for _, c := range []struct {
		id         string
		line       float64
		start, end int
	}{
		{"i", 0, 16, 19},
		{"a", 0, 6, 10},  // a wrapped line: its last word
		{"a", 1, 16, 17}, // a newline ends the line
		{"a", 2, 22, 25}, // the last line
	} {
		id := byID(t, p, c.id)
		r, _ := p.BoundingClientRect(id)
		doubleClickAt(p, r.X+r.W-3, r.Y+c.line*20+10)
		if st, _ := p.State(id); st.SelectionStart != c.start || st.SelectionEnd != c.end {
			t.Errorf("%s line %g: selected %d-%d, want %d-%d", c.id, c.line, st.SelectionStart, st.SelectionEnd, c.start, c.end)
		}
	}
}

// The ends of such a selection stand where Chrome puts them: between nodes
// around a line break, before the first text of the block that follows, inside
// the button that does, and past a table with nothing after it.
func TestDoubleClickBesideRange(t *testing.T) {
	const head = `<body style="margin:0;font:16px/20px Liberation Sans;width:300px">`
	for _, c := range []struct {
		name, body string
		y          float64
		ends       func(p *Page) (TextPosition, TextPosition)
	}{
		{"br", `<div id=a>one two<br>three</div>`, 10, func(p *Page) (TextPosition, TextPosition) {
			a := byID(t, p, "a")
			return TextPosition{a, 1}, TextPosition{a, 2}
		}},
		{"blocks", `<div>row one</div><div id=b>row two</div>`, 10, func(p *Page) (TextPosition, TextPosition) {
			return TextPosition{textNodeWith(t, p, "row one"), 7}, TextPosition{byID(t, p, "b"), 0}
		}},
		{"button", `<div>row one</div><button id=b>x</button>`, 10, func(p *Page) (TextPosition, TextPosition) {
			return TextPosition{textNodeWith(t, p, "row one"), 7}, TextPosition{byID(t, p, "b"), 0}
		}},
		{"table", `<table id=t><tr><td>cell one</td><td>cell two</td></tr></table>`, 12, func(p *Page) (TextPosition, TextPosition) {
			body := p.tree.Parent(byID(t, p, "t"))
			return TextPosition{textNodeWith(t, p, "cell two"), 5}, TextPosition{body, 1}
		}},
	} {
		p := newTestPage(t, head+c.body, 400, 300)
		doubleClickAt(p, 290, c.y)
		a, f := c.ends(p)
		if p.sel == nil || p.sel.anchor != a || p.sel.focus != f {
			t.Errorf("%s: selection %+v, want %v to %v", c.name, p.sel, a, f)
		}
	}
}
