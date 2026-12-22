package onerender

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"recursiveai.org/go/onehtml"
)

// charSystem is a provider of installed fonts that is not safe for concurrent
// use, which a provider need not be. Its answer depends on the character.
type charSystem struct {
	families map[string][]byte
	fallback map[rune][]byte
	emoji    []byte
	asked    []string
}

func (s *charSystem) Family(name string) [][]byte {
	s.asked = append(s.asked, name)
	if b, ok := s.families[name]; ok {
		return [][]byte{b}
	}
	return nil
}

func (s *charSystem) Fallback(r rune) []byte {
	s.asked = append(s.asked, string(r))
	return s.fallback[r]
}

func (s *charSystem) ColorEmojiFace() SystemFontFile {
	s.asked = append(s.asked, "emoji")
	return SystemFontFile{Data: s.emoji}
}

// glyphDump is the display list of a page with what its text was drawn with.
func glyphDump(p *Page) string {
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		return "error: " + err.Error()
	}
	var sb strings.Builder
	for i, it := range l.Items() {
		fmt.Fprintf(&sb, "%d %.3f %.3f %.3f %.3f", it.Kind, it.Rect.X, it.Rect.Y, it.Rect.W, it.Rect.H)
		if r := l.RunOf(i); r != nil {
			ids, x, y, _ := l.GlyphsOf(i)
			fmt.Fprintf(&sb, " %s %x %g %v %.3f %.3f", r.Face.Family, FaceKey(r.Face), r.Size, ids, x, y)
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

func drawnWith(fonts *Fonts, src string) (string, error) {
	doc, err := onehtml.ParseBytes([]byte(`<meta charset=utf-8><body style="margin:4px">` + src))
	if err != nil {
		return "", err
	}
	p := NewPage(Options{Width: 300, Height: 300, Fonts: fonts})
	if err := p.LoadDocument(doc); err != nil {
		return "", err
	}
	p.Layout()
	return glyphDump(p), nil
}

// sharedAsAlone draws the pages at the same time on one set of fonts, each on
// its own goroutine, and compares each with the page drawn alone.
func sharedAsAlone(t *testing.T, fonts func() *Fonts, pages ...string) {
	t.Helper()
	want := make([]string, len(pages))
	for i, src := range pages {
		var err error
		if want[i], err = drawnWith(fonts(), src); err != nil {
			t.Fatal(err)
		}
	}
	shared := fonts()
	var wg sync.WaitGroup
	start := make(chan struct{})
	for n := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			i := n % len(pages)
			if got, err := drawnWith(shared, pages[i]); err != nil || got != want[i] {
				t.Errorf("page %d beside others differs from the page alone (%v):\n%s\nalone:\n%s", i, err, got, want[i])
			}
		}()
	}
	close(start)
	wg.Wait()
}

// fontsOf returns a maker of fonts holding the faces given by family name and,
// when sys is not nil, a provider of installed fonts.
func fontsOf(t *testing.T, files map[string][]byte, sys func() SystemFonts) func() *Fonts {
	return func() *Fonts {
		f := &Fonts{}
		for _, family := range []string{"sans", "cjk", "var", "emoji", "ahem"} {
			data := files[family]
			if data == nil {
				continue
			}
			if err := f.AddFace(data, FaceOptions{Family: family}); err != nil {
				t.Fatal(err)
			}
		}
		if sys != nil {
			f.SetSystemFonts(sys())
		}
		return f
	}
}

func TestConcurrentPagesShareFaceCaches(t *testing.T) {
	sans := readFile(t, "testdata", "fonts", "LiberationSans-Regular.ttf")
	cjk := readFile(t, "testdata", "fonts", "NotoSansCJKjp-Regular-subset.otf")
	emoji := readFile(t, "testdata", "fonts", "NotoColorEmoji-COLRv1-subset.ttf")
	fonts := func(files map[string][]byte) func() *Fonts { return fontsOf(t, files, nil) }
	latin := map[string][]byte{"sans": sans}

	t.Run("size adjust", func(t *testing.T) {
		sharedAsAlone(t, fonts(latin), `<p style="font:16px sans;font-size-adjust:0.7">adjusted text</p>
			<p style="font:16px sans;font-size-adjust:cap-height 0.5">and again</p>`)
	})
	t.Run("small caps", func(t *testing.T) {
		sharedAsAlone(t, fonts(latin), `<p style="font:16px sans;font-variant-caps:all-small-caps">Small Capitals</p>`)
	})
	t.Run("spacing trim", func(t *testing.T) {
		const marks = "「。」（、）「。」（、）「。」"
		sharedAsAlone(t, fonts(map[string][]byte{"cjk": cjk}), `<div lang=ja style="font:16px cjk;width:100px">`+marks+`</div>
			<div lang=ja style="font:16px cjk;writing-mode:vertical-rl;height:100px">`+marks+`</div>`)
	})
	t.Run("variable weights", func(t *testing.T) {
		var src strings.Builder
		for w := 100; w <= 900; w += 100 {
			fmt.Fprintf(&src, `<div style="font:16px var;font-variation-settings:'wght' %d">weight</div>`, w)
		}
		sharedAsAlone(t, fonts(map[string][]byte{"var": withWeightAxis(t, sans)}), src.String())
	})
	t.Run("palettes and local faces", func(t *testing.T) {
		sharedAsAlone(t, fonts(map[string][]byte{"emoji": emoji, "sans": sans}),
			`<style>@font-palette-values --p { font-family: emoji; override-colors: 0 #f00 }
			@font-face { font-family: mine; src: local('Liberation Sans') }</style>
			<p style="font:16px emoji">😀<span style="font-palette:--p">😀</span></p>
			<p style="font:16px sans">registered</p><p style="font:16px mine">local</p>`)
	})
}

// Each of two fallback files covers both Ж and Д, so which of them a page
// draws with depends on which letter it asks for first.
func twoFallbacks(t *testing.T) map[rune][]byte {
	return map[rune][]byte{
		'Ж': readFile(t, "testdata", "fonts", "LiberationSerif-Regular.ttf"),
		'Д': readFile(t, "testdata", "fonts", "LiberationSans-Bold.ttf"),
	}
}

func TestConcurrentPagesShareSystemFonts(t *testing.T) {
	ahem := readFile(t, "testdata", "fonts", "Ahem.ttf")
	fallback := twoFallbacks(t)
	variable := withWeightAxis(t, readFile(t, "testdata", "fonts", "LiberationSans-Regular.ttf"))
	emoji := readFile(t, "testdata", "fonts", "NotoColorEmoji-CBDT-subset.ttf")
	fonts := fontsOf(t, map[string][]byte{"ahem": ahem}, func() SystemFonts {
		return &charSystem{families: map[string][]byte{"installed": variable}, fallback: fallback, emoji: emoji}
	})
	sharedAsAlone(t, fonts,
		`<p style="font:16px ahem">Ж Д 😀</p><p style="font:700 16px installed">bold</p>`,
		`<p style="font:16px ahem">Д Ж</p><p style="font:300 16px installed">light</p><p style="font:16px ahem">😀</p>`)
}

// Fallback faces another page brought into a shared Fonts change nothing about
// a page: it draws as it would alone.
func TestSystemFallbackIsThePagesOwn(t *testing.T) {
	ahem := readFile(t, "testdata", "fonts", "Ahem.ttf")
	sys := &charSystem{fallback: twoFallbacks(t)}
	fonts := fontsOf(t, map[string][]byte{"ahem": ahem}, func() SystemFonts { return sys })
	const first, second = `<p style="font:16px ahem">Ж</p>`, `<p style="font:16px ahem">Д Ж</p>`
	alone, err := drawnWith(fonts(), second)
	if err != nil {
		t.Fatal(err)
	}
	shared := fonts()
	if _, err := drawnWith(shared, first); err != nil {
		t.Fatal(err)
	}
	sys.asked = nil
	for range 2 {
		if got, err := drawnWith(shared, second); err != nil || got != alone {
			t.Fatalf("after another page (%v):\n%s\nalone:\n%s", err, got, alone)
		}
	}
	// The provider is still asked about a character only once.
	if len(sys.asked) != 1 || sys.asked[0] != "Д" {
		t.Fatalf("provider asked for %q", sys.asked)
	}
}

// The page tests above meet each cache among other work, whose own locks and
// pools can order the goroutines for the race detector. Here each cache of a
// fresh face is filled by goroutines that share nothing else.
func TestConcurrentFirstUseOfFaceCaches(t *testing.T) {
	sans := readFile(t, "testdata", "fonts", "LiberationSans-Regular.ttf")
	cjk := readFile(t, "testdata", "fonts", "NotoSansCJKjp-Regular-subset.otf")
	variable := withWeightAxis(t, sans)
	face := func(data []byte) *FontFace {
		f := &Fonts{}
		if err := f.AddFace(data, FaceOptions{Family: "f"}); err != nil {
			t.Fatal(err)
		}
		return f.faces[0]
	}
	// together runs use once on each of 8 goroutines, released at once, and
	// reports results that differ.
	together := func(t *testing.T, use func() any) {
		t.Helper()
		var wg sync.WaitGroup
		start := make(chan struct{})
		var got [8]any
		for i := range got {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				got[i] = use()
			}()
		}
		close(start)
		wg.Wait()
		for _, v := range got {
			if v != got[0] {
				t.Fatalf("goroutines got %v and %v", got[0], v)
			}
		}
	}
	t.Run("key", func(t *testing.T) {
		ff := face(sans)
		together(t, func() any { return FaceKey(ff) })
	})
	t.Run("aspects", func(t *testing.T) {
		ff := face(sans)
		together(t, func() any { return ff.aspect(FontSizeAdjustEx) })
	})
	t.Run("features", func(t *testing.T) {
		ff := face(sans)
		together(t, func() any { return ff.hasGSUBFeature("smcp") })
	})
	t.Run("halt trim", func(t *testing.T) {
		ff := face(cjk)
		together(t, func() any { return [2]float64{ff.haltTrim('\u3002', 16, 16), ff.haltTrimUnits('\u300c')} })
	})
	t.Run("instances", func(t *testing.T) {
		ff := face(variable)
		st := &Style{FontSize: 16, FontWeight: 700, FontStretch: 100, FontVariations: []FontVariation{{Tag: "wght", Value: 650}}}
		together(t, func() any {
			f, _ := ff.instance(st)
			return f
		})
	})

	fallback := twoFallbacks(t)
	system := func() *Fonts {
		f := &Fonts{}
		f.SetSystemFonts(&charSystem{families: map[string][]byte{"installed": sans}, fallback: fallback, emoji: sans})
		return f
	}
	t.Run("installed family", func(t *testing.T) {
		f := system()
		together(t, func() any { return f.systemFaces("installed")[0] })
	})
	t.Run("installed fallback", func(t *testing.T) {
		f := system()
		together(t, func() any { return f.systemFallback(sysAsk{r: '\u0416'})[0] })
	})
	t.Run("installed emoji", func(t *testing.T) {
		f := system()
		together(t, func() any { return f.systemEmoji(f.sys.(ColorEmojiFont))[0] })
	})
}
