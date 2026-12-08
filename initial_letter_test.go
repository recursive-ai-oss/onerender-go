package onerender

import "testing"

// ilRects paints the page and returns the root-space rectangles of the filled
// boxes, in paint order.
func ilRects(t *testing.T, p *Page) []Rect {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var out []Rect
	for _, it := range l.All() {
		if it.Kind == ItemFillRect {
			out = append(out, it.Root)
		}
	}
	return out
}

// ilRuns returns the root-space boxes of the glyph runs, in paint order.
func ilRuns(t *testing.T, p *Page) []Rect {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var out []Rect
	for _, it := range l.All() {
		if it.Kind == ItemGlyphRun {
			out = append(out, it.Root)
		}
	}
	return out
}

const ilHead = `<style>body{margin:0}#s{font:20px/24px 'Liberation Mono';width:300px}#s::first-letter{initial-letter:3 drop;background:lime}`

// text-indent moves the start of the originating line, and the initial letter
// with it; the text after the letter then follows it without a second indent
// (CSS Inline 3 section 7.8.2).
func TestInitialLetterTextIndent(t *testing.T) {
	left := func(css string) (box, text float64) {
		p := newTestPage(t, ilHead+css+`</style><div id=s>Abc<br>def<br>ghi<br>jkl</div>`, 400, 300)
		rs := ilRects(t, p)
		if len(rs) == 0 {
			t.Fatal("the letter paints no background")
		}
		runs := ilRuns(t, p)
		return rs[0].X, runs[len(runs)-4].X // the run of "bc" after the letter
	}
	b0, t0 := left("")
	b1, t1 := left("#s{text-indent:10px}")
	if !near(b1-b0, 10) {
		t.Errorf("indent moved the letter by %v, want 10", b1-b0)
	}
	// The letter's own line is indented too, so its box is 10px wider and the
	// text beside it moves by 20, not by a further indent of its own.
	if !near(t1-t0, 20) {
		t.Errorf("indent moved the text beside the letter by %v, want 20", t1-t0)
	}
}

// A float on the letter's side does not sit beside an initial letter; it goes
// below it (CSS Inline 3 section 7.9.3).
func TestInitialLetterFloatGoesBelow(t *testing.T) {
	p := newTestPage(t, ilHead+`.f{float:left;width:30px;height:20px;background:blue}</style><div id=s>Abc<br><div class=f id=f></div>def<br>ghi<br>jkl<br>mno</div>`, 400, 300)
	f := rectOf(t, p, "f")
	rs := ilRects(t, p)
	letter := rs[0]
	if f.Y < letter.Y+letter.H-1e-6 {
		t.Errorf("float at y=%v sits beside the letter, which ends at %v", f.Y, letter.Y+letter.H)
	}
	if f.X > 0.01 {
		t.Errorf("float at x=%v, want the container's left edge", f.X)
	}
}

// The initial letter of a following block clears the letter before it, and
// its line moves down with it (CSS Inline 3 section 7.9.2).
func TestInitialLetterClearsPreviousLetter(t *testing.T) {
	p := newTestPage(t, ilHead+`</style><div id=s>Abc<br>Def</div><div id=t style="font:20px/24px 'Liberation Mono';width:300px"><style>#t::first-letter{initial-letter:3 drop;background:lime}</style>XYZ<br>ABC</div>`, 400, 400)
	rs := ilRects(t, p)
	if len(rs) < 2 {
		t.Fatalf("got %d letter boxes, want 2", len(rs))
	}
	a, b := rs[0], rs[1]
	if b.Y < a.Y+a.H-1e-6 {
		t.Errorf("second letter at y=%v overlaps the first, which ends at %v", b.Y, a.Y+a.H)
	}
	if b.X > a.X+0.01 {
		t.Errorf("second letter at x=%v, want it under the first at x=%v", b.X, a.X)
	}
	line := rectOf(t, p, "t")
	runs := ilRuns(t, p)
	// the first glyph run of the second block after its letter is its first line
	last := runs[len(runs)-2]
	if last.Y < b.Y-1 {
		t.Errorf("first line at y=%v rose above its letter at %v (block at %v)", last.Y, b.Y, line.Y)
	}
}

// A preserved tab before the letter belongs to it, and the letter's box is
// as wide as the tab stops and the letter make it (CSS Text 3 section 4.2).
func TestInitialLetterWithTab(t *testing.T) {
	p := newTestPage(t, ilHead+`#s{white-space:pre}</style><div id=s>	Abc
def
ghi
jkl</div>`, 600, 300)
	rs := ilRects(t, p)
	if len(rs) == 0 {
		t.Fatal("no letter background")
	}
	runs := ilRuns(t, p)
	// the tab advances to 8 spaces of the text's own font: 8 * 12px
	if w := rs[0].W; w < 96+20 {
		t.Errorf("letter box is %v wide, want it to hold a 96px tab and the letter", w)
	}
	text := runs[len(runs)-4].X
	if text < rs[0].X+rs[0].W-1.5 {
		t.Errorf("text beside the letter starts at %v, inside the letter box ending at %v", text, rs[0].X+rs[0].W)
	}
}

// A decoration on the letter is placed by the font size of the text beside
// it, not by the letter's much larger used size (observed in browsers).
func TestInitialLetterDecorationFollowsText(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}#s{font:20px/24px 'Liberation Mono';width:300px;text-decoration:underline;text-decoration-color:black;color:transparent}#s::first-letter{initial-letter:3 drop;text-decoration:underline;text-decoration-color:black}</style><div id=s>Abc<br>def<br>ghi<br>jkl</div>`, 400, 300)
	var lines []Rect
	for _, r := range ilRects(t, p) {
		if r.H <= 3 {
			lines = append(lines, r)
		}
	}
	if len(lines) < 3 {
		t.Fatalf("got %d underlines, want one per line and one for the letter", len(lines))
	}
	// The letter is the underline that starts at the left edge and is the
	// widest; the first line's is the topmost of the others. The letter's
	// lies on the third baseline, so exactly two lines below the first
	// line's; an offset scaled by the letter's size would add several
	// pixels.
	var letter, first Rect
	for _, r := range lines {
		if letter.W == 0 || r.W > letter.W {
			letter = r
		}
	}
	first = Rect{Y: 1e9}
	for _, r := range lines {
		if r != letter && r.Y < first.Y {
			first = r
		}
	}
	if d := letter.Y - first.Y; d < 47 || d > 49 {
		t.Errorf("letter underline %v below the first line's, want about 48", d)
	}
}

// A letter smaller than its sink aligns with the top of the first line and
// its exclusion runs to the end of the sink-th line (CSS Inline 3 section
// 7.6.1).
func TestInitialLetterOverSunk(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}#s{font:20px/24px 'Liberation Mono';width:300px}#s::first-letter{initial-letter:2 3;background:lime}.f{float:left;width:30px;height:10px;background:blue}</style><div id=s>Abc<br>def<br><span class=f id=f></span>ghi<br>jkl<br>mno</div>`, 400, 300)
	letter := ilRects(t, p)[0]
	if letter.Y > 24 {
		t.Errorf("letter top at %v, want it at the first line", letter.Y)
	}
	if f := rectOf(t, p, "f"); f.Y < 72-1e-6 {
		t.Errorf("float at y=%v sits beside the letter's exclusion, which runs to 72", f.Y)
	}
}

// In a vertical block the letter's em box is centred on the size lines it
// spans from the first line, whatever the sink.
func TestInitialLetterVerticalCentre(t *testing.T) {
	for _, sink := range []string{"drop", "raise", "2"} {
		p := newTestPage(t, `<style>body{margin:0}#s{font:20px/24px 'Liberation Mono';height:300px;writing-mode:vertical-lr}#s::first-letter{initial-letter:3 `+sink+`;background:lime}</style><div id=s>Abc<br>def<br>ghi<br>jkl<br>mno</div>`, 400, 400)
		letter := ilRects(t, p)[0]
		if c := letter.X + letter.W/2; c < 35.5 || c > 36.5 {
			t.Errorf("%s: letter centred at x=%v, want 36 (the middle of three 24px lines)", sink, c)
		}
	}
}
