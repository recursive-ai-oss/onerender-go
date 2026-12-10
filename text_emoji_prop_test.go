package onerender

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// colourFontSet holds Liberation Sans and the colour emoji subset, so a page
// and its fresh twin shape the same text.
func colourFontSet(tb testing.TB, subset string) *Fonts {
	tb.Helper()
	f := &Fonts{}
	read := func(n string) []byte {
		d, err := os.ReadFile(filepath.Join("testdata", "fonts", n+".ttf"))
		if err != nil {
			tb.Fatal(err)
		}
		return d
	}
	if _, err := f.Add(read("LiberationSans-Regular")); err != nil {
		tb.Fatal(err)
	}
	if err := f.AddFace(read("NotoColorEmoji-"+subset+"-subset"), FaceOptions{Family: "Emoji"}); err != nil {
		tb.Fatal(err)
	}
	return f
}

// runsDump lists every glyph run of a paint with its face, text, glyph count
// and origin: what an incremental update must reproduce exactly.
func runsDump(tb testing.TB, p *Page) string {
	tb.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		tb.Fatal(err)
	}
	var sb strings.Builder
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		fmt.Fprintf(&sb, "%d k%d %.3f,%.3f,%.3f,%.3f", i, it.Kind, it.Rect.X, it.Rect.Y, it.Rect.W, it.Rect.H)
		if rd := l.RunOf(i); rd != nil {
			fmt.Fprintf(&sb, " %q %q", rd.Face.Family, rd.Text)
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// Editing a page that mixes text and colour emoji (style, size, variation
// selectors, width) gives the geometry and glyph runs a fresh page has.
func TestEmojiIncrementalEqualsFresh(t *testing.T) {
	if testing.Short() {
		t.Skip("property test")
	}
	glyphs := []string{"😀", "👍🏽", "❤️", "❤", "🇺🇸", "1️⃣", "👨‍👩‍👧", "a", "bc", " "}
	for _, subset := range []string{"COLRv1", "CBDT"} {
		for seed := int64(1); seed <= 12; seed++ {
			rng := rand.New(rand.NewSource(seed))
			var sb strings.Builder
			sb.WriteString(`<meta charset=utf-8><style>body{margin:0;font:18px/1.2 'Liberation Sans'}div{width:200px}</style>`)
			const n = 5
			for i := 0; i < n; i++ {
				fmt.Fprintf(&sb, `<div id=d%d><span id=s%d>`, i, i)
				for k := rng.Intn(6) + 1; k > 0; k-- {
					sb.WriteString(glyphs[rng.Intn(len(glyphs))])
				}
				sb.WriteString(`</span> text</div>`)
			}
			doc, err := onehtml.ParseBytes([]byte(sb.String()))
			if err != nil {
				t.Fatal(err)
			}
			p := NewPage(Options{Width: 400, Height: 300, Fonts: colourFontSet(t, subset)})
			if err := p.LoadDocument(doc); err != nil {
				t.Fatal(err)
			}
			p.Layout()
			for step := 0; step < 10; step++ {
				var edit string
				id := fmt.Sprintf("s%d", rng.Intn(n))
				switch rng.Intn(4) {
				case 0:
					id = strings.Replace(id, "s", "d", 1)
					edit = fmt.Sprintf("width:%dpx;font-size:%dpx", 30+rng.Intn(250), 10+rng.Intn(40))
				case 1:
					edit = fmt.Sprintf("font-variant-emoji:%s", []string{"normal", "text", "emoji", "unicode"}[rng.Intn(4)])
				case 2:
					edit = fmt.Sprintf("font-family:%s;opacity:%.2f", []string{"'Liberation Sans'", "Emoji", "serif"}[rng.Intn(3)], rng.Float64())
				default:
					edit = fmt.Sprintf("letter-spacing:%dpx;color:rgb(%d,10,10)", rng.Intn(5), rng.Intn(255))
				}
				ed := doc.Edit()
				if err := ed.SetAttribute(p.DOMNode(byID(t, p, id)), "style", edit); err != nil {
					t.Fatal(err)
				}
				cs := ed.Commit()
				if _, err := p.Update(cs.New, cs); err != nil {
					t.Fatal(err)
				}
				doc = cs.New
				p.Layout()
				fresh := NewPage(Options{Width: 400, Height: 300, Fonts: colourFontSet(t, subset)})
				if err := fresh.LoadDocument(doc); err != nil {
					t.Fatal(err)
				}
				fresh.Layout()
				if a, b := dumpGeometry(p), dumpGeometry(fresh); a != b {
					t.Fatalf("%s seed %d step %d (%s #%s): geometry differs\nincremental:\n%.1200s\nfresh:\n%.1200s", subset, seed, step, edit, id, a, b)
				}
				if a, b := runsDump(t, p), runsDump(t, fresh); a != b {
					t.Fatalf("%s seed %d step %d (%s #%s): display list differs\nincremental:\n%.1200s\nfresh:\n%.1200s", subset, seed, step, edit, id, a, b)
				}
			}
		}
	}
}
