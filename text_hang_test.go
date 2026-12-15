package onerender

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hangRun is a glyph run of a painted page in root coordinates.
type hangRun struct {
	text string
	box  Rect
}

func hangRuns(t *testing.T, p *Page) []hangRun {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var out []hangRun
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemGlyphRun {
			out = append(out, hangRun{l.RunOf(i).Text, it.Root})
		}
	}
	return out
}

// cjkTestFonts returns the Liberation faces, Ahem and a subset of Noto Sans CJK
// JP, whose content area is taller than its em.
func cjkTestFonts(t *testing.T) *Fonts {
	t.Helper()
	f := &Fonts{}
	for _, n := range []string{"LiberationSans-Regular.ttf", "LiberationSerif-Regular.ttf", "Ahem.ttf", "NotoSansCJKjp-Regular-subset.otf"} {
		b, err := os.ReadFile(filepath.Join("testdata", "fonts", n))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Add(b); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func cjkPage(t *testing.T, body string) *Page {
	t.Helper()
	p := NewPage(Options{Width: 800, Height: 600, Fonts: cjkTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, "<!DOCTYPE html><meta charset=utf-8><body style=\"margin:0\" lang=ja>"+body)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	return p
}

func runWith(t *testing.T, rs []hangRun, text string, nth int) hangRun {
	t.Helper()
	for _, r := range rs {
		if r.text == text {
			if nth == 0 {
				return r
			}
			nth--
		}
	}
	t.Fatalf("no run %q", text)
	return hangRun{}
}

// Marks and annotations hang from the font's content area: how far they stand
// from the text does not depend on the line-height, which only adds room
// around them, and a line with half-leading to spare takes them in without
// growing (observed in browsers).
func TestMarksAndAnnotationsHangFromContentArea(t *testing.T) {
	gap := func(css string, ruby bool) (float64, float64) {
		var body string
		if ruby {
			body = `<div id=d style="font:20px 'Liberation Serif';` + css + `"><ruby>HH<rt>xx</rt></ruby></div>`
		} else {
			body = `<div id=d style="font:20px 'Liberation Serif';text-emphasis:filled dot;` + css + `">HH</div>`
		}
		p := newTestPage(t, "<!DOCTYPE html><body style=\"margin:0\">"+body, 800, 600)
		rs := hangRuns(t, p)
		var text, note hangRun
		for _, r := range rs {
			switch r.text {
			case "HH":
				text = r
			case "xx", "\u2022":
				note = r
			}
		}
		if ruby && note.text == "" || text.text == "" {
			t.Fatalf("runs %v", rs)
		}
		if !ruby {
			// the mark is the only other run
			for _, r := range rs {
				if r.text != "HH" {
					note = r
				}
			}
		}
		return text.box.Y - note.box.Y, rectOf(t, p, "d").H
	}
	for _, ruby := range []bool{false, true} {
		base, _ := gap("line-height:normal", ruby)
		for _, lh := range []string{"3", "5"} {
			g, h := gap("line-height:"+lh, ruby)
			if math.Abs(g-base) > 1.01 {
				t.Errorf("ruby=%v line-height %s: text stands %.2f below its note, %.2f with line-height normal", ruby, lh, g, base)
			}
			if want := 20 * map[string]float64{"3": 3, "5": 5}[lh]; h != want {
				t.Errorf("ruby=%v line-height %s: line is %.2f high, want %.2f (the half-leading holds the note)", ruby, lh, h, want)
			}
		}
	}
}

// The annotation of a ruby over a vertical line hangs from the base the same
// way, and marks and annotations of a font taller than its em stand where
// each other do.
func TestMarksOfTallFontStandWhereAnnotationsDo(t *testing.T) {
	same := func(name, marks, ruby, text string) {
		t.Helper()
		a := cjkPage(t, marks)
		b := cjkPage(t, ruby)
		ra, rb := hangRuns(t, a), hangRuns(t, b)
		ma, mb := runWith(t, ra, "\u25cf", 0), runWith(t, rb, "\u25cf", 0)
		// A mark of a vertical line stands upright (CSS Text Decoration 4
		// section 3.2) where the annotation's glyph is turned with the line,
		// so their boxes are turned versions of each other: compare centres.
		cx := func(r Rect) (float64, float64) { return r.X + r.W/2, r.Y + r.H/2 }
		ax, ay := cx(ma.box)
		bx, by := cx(mb.box)
		if math.Abs(ax-bx) > 0.01 || math.Abs(ay-by) > 0.01 {
			t.Errorf("%s: first mark at %v, annotation at %v", name, ma.box, mb.box)
		}
		if ta, tb := runWith(t, ra, text, 0), runWith(t, rb, text, 0); ta.box != tb.box {
			t.Errorf("%s: text at %v, beside the annotation at %v", name, ta.box, tb.box)
		}
	}
	const cjk = "\u4e16"
	same("vertical under",
		`<div style="line-height:5;text-emphasis:circle;writing-mode:vertical-lr;text-emphasis-position:left over">`+cjk+`</div>`,
		`<div style="line-height:5;writing-mode:vertical-rl;ruby-position:under"><ruby>`+cjk+`<rt>&#x25CF;</rt></ruby></div>`, cjk)
	same("vertical over",
		`<div style="line-height:5;text-emphasis:circle;writing-mode:vertical-rl;text-emphasis-position:right over">`+cjk+`</div>`,
		`<div style="line-height:5;writing-mode:vertical-rl;ruby-position:over"><ruby>`+cjk+`<rt>&#x25CF;</rt></ruby></div>`, cjk)
	same("horizontal over",
		`<div style="line-height:5;text-emphasis:circle">`+cjk+`</div>`,
		`<div style="line-height:5"><ruby>`+cjk+`<rt>&#x25CF;</rt></ruby></div>`, cjk)
}

// Emphasis marks on a ruby base stand outside its annotations, which hang
// from the base; a ruby of the same text with the marks as outer annotations
// puts them in the same places, over and under.
func TestMarksOutsideAnnotationsMatchNestedRuby(t *testing.T) {
	for _, side := range []string{"over", "under"} {
		a := cjkPage(t, `<div id=d style="line-height:5;ruby-position:`+side+`;text-emphasis-position:`+side+` right"><span style="text-emphasis:circle"><ruby>\u4e16<rt>\u65e5</rt></ruby></span></div>`)
		b := cjkPage(t, `<div id=d style="line-height:5;ruby-position:`+side+`"><ruby><ruby>\u4e16<rt>\u65e5</rt></ruby><rt>&#x25CF;</rt></ruby></div>`)
		ra, rb := hangRuns(t, a), hangRuns(t, b)
		if ma, mb := runWith(t, ra, "\u25cf", 0), runWith(t, rb, "\u25cf", 0); ma.box.Y != mb.box.Y || ma.box.H != mb.box.H {
			t.Errorf("%s: mark at %v, outer annotation at %v", side, ma.box, mb.box)
		}
		if ha, hb := rectOf(t, a, "d"), rectOf(t, b, "d"); ha != hb {
			t.Errorf("%s: boxes differ", side)
		}
	}
}

// An annotation over its base is painted after the base, so that where their
// edges meet it lies on top.
func TestAnnotationOverBasePaintsAfterBase(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0;font:20px 'Liberation Serif'"><ruby>HH<rt>xx</rt></ruby>`, 800, 600)
	var order []string
	for _, r := range hangRuns(t, p) {
		order = append(order, r.text)
	}
	if got := strings.Join(order, ","); got != "HH,xx" {
		t.Errorf("paint order %s, want HH,xx", got)
	}
}

// An initial letter beside a first line with a ruby over it sits level with
// the text that the annotation's room (less what the half-leading holds)
// pushed down.
func TestInitialLetterOverRubyWithLeading(t *testing.T) {
	const css = `<style>.s{font:20px/24px Ahem;width:230px}.i::first-letter{initial-letter:3 drop}.f{float:left;height:80px;width:80px;margin-top:10px}</style>`
	a := newTestPage(t, "<!DOCTYPE html>"+css+`<body style="margin:0"><div class="s i">Abc <ruby>xyz<rt>XYZ</rt></ruby><br>def<br>ghi<br>jkl<br>`, 800, 600)
	b := newTestPage(t, "<!DOCTYPE html>"+css+`<body style="margin:0"><div class=s><div class=f></div>bc <ruby>xyz<rt>XYZ</rt></ruby><br>def<br>ghi<br>jkl<br>`, 800, 600)
	ra, rb := hangRuns(t, a), hangRuns(t, b)
	// The stand-in float in the second page is where the letter belongs: its
	// top margin is the room the annotation takes above the first line.
	if letter := runWith(t, ra, "A", 0); letter.box.Y != 10 || letter.box.X != 0 || letter.box.H != 80 {
		t.Errorf("letter at %v, want a box 80 high at 0,10", letter.box)
	}
	if ta, tb := runWith(t, ra, "def", 0), runWith(t, rb, "def", 0); ta.box != tb.box {
		t.Errorf("second line at %v, want %v", ta.box, tb.box)
	}
}

// A language tag with a script subtag that is not an ideographic or Korean
// one keeps the Latin standard font.
func TestInitialFontFamilyHonoursScriptSubtag(t *testing.T) {
	f := cjkTestFonts(t)
	primary := func(lang string) string {
		st := NewStyle()
		st.FontFamily = []string{"serif"}
		st.FontFamilyInitial = true
		st.Lang = lang
		c := newFontSet(f).resolve(st)
		if c.primary == nil {
			return ""
		}
		return c.primary.Family
	}
	for lang, want := range map[string]string{
		"ja": "noto sans cjk jp", "ja-Jpan": "noto sans cjk jp", "ja-JP-x-a": "noto sans cjk jp",
		"zh-yue-Latn": "liberation serif", "ja-Latn": "liberation serif", "en": "liberation serif",
	} {
		if got := primary(lang); got != want {
			t.Errorf("lang %q: primary %q, want %q", lang, got, want)
		}
	}
}
