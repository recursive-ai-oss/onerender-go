package onerender

import "testing"

const pseudoBase = `<style>body{margin:0;font:16px "Liberation Serif"}`

func TestFirstLetterSkipsInsideMarker(t *testing.T) {
	// CSS Pseudo-Elements 4 section 3.2: the item's own marker is not content
	// of its first formatted line, so the letter is the first of the text.
	p := newTestPage(t, pseudoBase+`ol{margin:0;padding:0}li{list-style-position:inside}li::first-letter{font-size:40px}</style>
<ol><li id=a>item</li></ol>`, 400, 200)
	a := byID(t, p, "a")
	m := p.Tree().PseudoNode(a, PseudoMarker)
	mr := p.TextRects(p.Tree().FirstChild(m))
	tr := p.TextRects(textChild(t, p, "a"))
	if len(mr) == 0 || len(tr) < 2 {
		t.Fatalf("marker rects %v, text rects %v", mr, tr)
	}
	if mr[0].H > 25 {
		t.Errorf("the marker took the first-letter size: %v", mr[0])
	}
	if tr[0].H < 35 {
		t.Errorf("the letter of the text is %v high, want the first-letter size", tr[0].H)
	}
}

func TestFirstLetterSkipsMarkerBlockOfListItemChild(t *testing.T) {
	// The anonymous block that holds only the inside marker of an item whose
	// content is a block does not take the first letter from that block.
	p := newTestPage(t, pseudoBase+`ol{margin:0;padding:0}li{list-style-position:inside}li::first-letter{font-size:40px}</style>
<ol><li><div id=d>item</div></li></ol>`, 400, 200)
	tr := p.TextRects(textChild(t, p, "d"))
	if len(tr) < 2 || tr[0].H < 35 {
		t.Errorf("text rects %v, want the first letter enlarged", tr)
	}
}

func TestFirstLetterNotOnFormControls(t *testing.T) {
	// The text of a form control is not content of the formatted lines of a
	// block that holds it, nor of the control itself.
	p := newTestPage(t, pseudoBase+`.d::first-letter{font-size:60px}.c::first-letter{font-size:60px}.c>input{display:block}</style>
<input id=i class=d value="Some text"><div class=c><input id=j value="More text"></div>`, 400, 300)
	for _, id := range []string{"i", "j"} {
		if r := rectOf(t, p, id); r.H > 40 {
			t.Errorf("#%s is %v high: ::first-letter reached its text", id, r.H)
		}
	}
}

func TestMarkerWrapsAndKeepsTextAligned(t *testing.T) {
	// ::marker supports line-break and overflow-wrap, so an inside marker in a
	// box of no width breaks per character, and its trailing space hangs
	// instead of taking a line.
	p := newTestPage(t, pseudoBase+`ol{margin:0;padding:0;width:50px;float:left}li{list-style-position:inside;width:0}
#a{list-style-type:"ab";line-break:anywhere}#b{list-style-type:decimal;overflow-wrap:anywhere}</style>
<ol><li id=a></li><li id=b></li></ol>`, 400, 200)
	if h := rectOf(t, p, "a").H; h < 30 || h > 40 {
		t.Errorf("li a = %v high, want two lines", h)
	}
	if h := rectOf(t, p, "b").H; h < 30 || h > 40 {
		t.Errorf("li b = %v high, want two lines (the space hangs)", h)
	}
}

func TestOverflowWrapInBoxOfNoWidth(t *testing.T) {
	// CSS Text 3 section 5.5: a line holds at least one character unit even
	// when none fits, so a word breaks between its clusters.
	p := newTestPage(t, pseudoBase+`div{float:left;width:0;overflow-wrap:anywhere}</style><div id=a>ab</div><div id=b style="white-space:pre-wrap">ab </div>`, 400, 200)
	for _, id := range []string{"a", "b"} {
		if h := rectOf(t, p, id).H; h < 30 || h > 40 {
			t.Errorf("#%s = %v high, want two lines", id, h)
		}
	}
}

func TestMarkerIgnoresTextIndentAndAlign(t *testing.T) {
	// CSS Lists 3 section 3.1.2: text-indent does not apply to ::marker nor
	// inherit into it; its lines align to the end.
	p := newTestPage(t, pseudoBase+`ol{margin:0;padding:0 0 0 60px}li{text-indent:100px;text-align:start}</style><ol><li id=a><div>x</div></li></ol>`, 400, 200)
	a := byID(t, p, "a")
	m := p.Tree().PseudoNode(a, PseudoMarker)
	r, ok := p.BoundingClientRect(m)
	if !ok || r.X < 0 || r.X > 60 {
		t.Errorf("marker at %v, want it left of the item's content at 60", r)
	}
}

func TestGridMarkerKeepsItsDisplay(t *testing.T) {
	// An outside marker whose display is grid stays a grid container.
	p := newTestPage(t, pseudoBase+`ol{margin:0;padding:0 0 0 60px}li::marker{content:"X";display:grid;grid-template-columns:auto 10px}</style><ol><li id=a>x</li></ol>`, 400, 200)
	a := byID(t, p, "a")
	r, _ := p.BoundingClientRect(p.Tree().PseudoNode(a, PseudoMarker))
	if r.W < 15 {
		t.Errorf("marker is %v wide, want the text plus the 10px track", r.W)
	}
}

func TestPlaceholderPseudoColor(t *testing.T) {
	// CSS Pseudo-Elements 4 section 4.3: author rules style ::placeholder,
	// on every kind of text field.
	p := newTestPage(t, `<style>::placeholder{color:rgb(0,128,0)}</style><input id=n type=number placeholder="P"><input id=m placeholder="Q">`, 400, 200)
	for _, id := range []string{"n", "m"} {
		c := p.forms.ctls[byID(t, p, id)]
		got := p.tree.nodes[c.kidPH].style.Color
		if got.G < 0.49 || got.R != 0 {
			t.Errorf("#%s placeholder colour = %+v, want green", id, got)
		}
	}
}

func TestSliderFillAndStandardParts(t *testing.T) {
	// ::slider-track, ::slider-thumb and ::slider-fill style a range input;
	// the fill runs from the start of the track to the middle of the thumb.
	p := newTestPage(t, `<style>body{margin:0}input{appearance:none}::slider-fill{background:rgb(0,128,0)}::slider-track{background:blue;height:6px}</style><input id=n type=range value=50>`, 400, 200)
	c := p.forms.ctls[byID(t, p, "n")]
	if c.kidRF == NoNode {
		t.Fatal("no fill box")
	}
	track, _ := p.BoundingClientRect(c.kidRT)
	fill, _ := p.BoundingClientRect(c.kidRF)
	thumb, _ := p.BoundingClientRect(c.kidRTh)
	if track.H != 6 || fill.X != track.X || near(fill.W, 0) {
		t.Errorf("track %v fill %v", track, fill)
	}
	if !near(fill.X+fill.W, thumb.X+thumb.W/2) {
		t.Errorf("fill ends at %v, thumb middle at %v", fill.X+fill.W, thumb.X+thumb.W/2)
	}
}

func TestFirstLineOpacityFadesText(t *testing.T) {
	// CSS Pseudo-Elements 4 section 3.1: opacity applies to ::first-line.
	_, l := paintPage(t, `<body style="margin:0;font:16px Liberation Serif"><style>p::first-line{opacity:0}</style><p>First<br>Second</p>`)
	var first, second float32 = -1, -1
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind != ItemGlyphRun {
			continue
		}
		switch r := l.RunOf(i); r.Text {
		case "First":
			first = r.Color.A
		case "Second":
			second = r.Color.A
		}
	}
	if first != 0 || second != 1 {
		t.Errorf("alpha of the first line %v and the second %v, want 0 and 1", first, second)
	}
}

func TestFirstLetterPunctuationKeepsMarks(t *testing.T) {
	// A mark stays with the punctuation before the letter.
	p := newTestPage(t, pseudoBase+`div::first-letter{font-size:40px}</style><div id=a>&#x104e;&#x300;T&#x300;&#x104e;&#x300;est</div>`, 400, 200)
	tr := p.TextRects(textChild(t, p, "a"))
	if len(tr) != 2 {
		t.Fatalf("text rects %v, want the letter and the rest", tr)
	}
}

func TestFlexMarkerItemsSitAtTheEnd(t *testing.T) {
	// An outside marker's content sits at the end of its box; a flex marker
	// puts its item there too.
	_, l := paintPage(t, `<body style="margin:0;font:16px Liberation Serif"><style>ol{margin:0;padding:0 0 0 100px}li::marker{content:"X";display:flex;width:100px}</style><ol><li>B</li></ol>`)
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind == ItemGlyphRun && l.RunOf(i).Text == "X" {
			if x := l.RunOf(i).Origin[0]; x < 85 {
				t.Errorf("X starts at %v, want it at the end of the 100px marker box", x)
			}
			return
		}
	}
	t.Error("no glyph run for the marker text")
}

func TestInsideMarkerStaysInOnePiece(t *testing.T) {
	// A marker with no white-space of its own keeps its spaces and does not
	// wrap unless line-break, word-break, overflow-wrap or hyphens ask it to.
	p := newTestPage(t, pseudoBase+`ol{margin:0;padding:0;width:50px;float:left}li{list-style-position:inside;width:0;list-style-type:"ab cd"}</style><ol><li id=a></li></ol>`, 400, 200)
	if h := rectOf(t, p, "a").H; h > 20 {
		t.Errorf("li = %v high, want one line", h)
	}
}
