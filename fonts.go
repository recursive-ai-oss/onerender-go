package onerender

import (
	"errors"
	"math"
	"sort"
	"strconv"

	"recursiveai.org/go/onefont"
)

// FontFace is one registered font face with the properties font matching
// reads. It is created by [Fonts.Add].
type FontFace struct {
	// Face is the parsed font.
	Face *onefont.Face
	// Family is the family name the face was registered under (lower-cased
	// ASCII for matching).
	Family string
	// Weight is the face's weight (100..900), Italic whether it is slanted,
	// Stretch its width as a percentage.
	Weight  int
	Italic  bool
	Stretch float64
	upem    float64
	m       onefont.Metrics
}

// Fonts is the set of faces a page can use. The host fills it; nothing is
// read from the system. The zero value is empty and ready to use.
//
// A Fonts is not safe for concurrent use while it is being filled; after
// that, pages built on it may be used one per goroutine.
type Fonts struct {
	faces   []*FontFace
	byName  map[string][]*FontFace
	generic map[string]string
	chains  map[string]*fontChain
	gen     int
}

// ErrNoFonts is returned when a font file has no usable face.
var ErrNoFonts = errors.New("onerender: no usable font in the data")

// Add registers every face of a TrueType, OpenType or collection file under
// the family names the font states. It returns the number of faces added.
func (f *Fonts) Add(data []byte) (int, error) {
	n, err := onefont.NumFaces(data)
	if err != nil || n == 0 {
		if err == nil {
			err = ErrNoFonts
		}
		return 0, err
	}
	if n > 64 {
		n = 64
	}
	added := 0
	for i := 0; i < n; i++ {
		face, err := onefont.Parse(data, onefont.WithFace(i))
		if err != nil {
			continue
		}
		if f.addFace(face) {
			added++
		}
	}
	if added == 0 {
		return 0, ErrNoFonts
	}
	return added, nil
}

func (f *Fonts) addFace(face *onefont.Face) bool {
	m := face.Metrics()
	if m.UnitsPerEm <= 0 {
		return false
	}
	ff := &FontFace{Face: face, Family: asciiLower(face.Family()), Weight: m.Weight, Italic: m.IsItalic, Stretch: 100, upem: float64(m.UnitsPerEm), m: m}
	if ff.Weight == 0 {
		ff.Weight = 400
		if m.IsBold {
			ff.Weight = 700
		}
	}
	if f.byName == nil {
		f.byName = map[string][]*FontFace{}
	}
	f.faces = append(f.faces, ff)
	f.byName[ff.Family] = append(f.byName[ff.Family], ff)
	f.chains = nil
	f.gen++
	return true
}

// SetGeneric maps a generic family keyword (serif, sans-serif, monospace,
// system-ui, ...) to a registered family name. Without a mapping the
// Liberation families are used when registered.
func (f *Fonts) SetGeneric(keyword, family string) {
	if f.generic == nil {
		f.generic = map[string]string{}
	}
	f.generic[asciiLower(keyword)] = asciiLower(family)
	f.chains = nil
	f.gen++
}

var defaultAliases = map[string]string{
	"sans-serif": "liberation sans", "system-ui": "liberation sans", "ui-sans-serif": "liberation sans",
	"-apple-system": "liberation sans", "blinkmacsystemfont": "liberation sans", "arial": "liberation sans", "helvetica": "liberation sans",
	"serif": "liberation serif", "ui-serif": "liberation serif", "times new roman": "liberation serif", "times": "liberation serif",
	"monospace": "liberation mono", "ui-monospace": "liberation mono", "courier new": "liberation mono", "courier": "liberation mono",
	"calibri": "carlito", "cambria": "caladea",
}

func (f *Fonts) familyFaces(name string) []*FontFace {
	key := asciiLower(name)
	if g, ok := f.generic[key]; ok {
		key = g
	} else if a, ok := defaultAliases[key]; ok {
		key = a
	}
	return f.byName[key]
}

// match picks the face of a family for weight and style (CSS Fonts 4
// section 5.2: stretch, then style, then weight).
func matchFace(faces []*FontFace, weight float64, style FontStyle, stretch float64) *FontFace {
	if len(faces) == 0 {
		return nil
	}
	best := faces[0]
	bestScore := math.Inf(1)
	wantItalic := style != FontStyleNormal
	for _, c := range faces {
		score := math.Abs(c.Stretch-stretch) * 1e6
		if c.Italic != wantItalic {
			score += 1e5
		}
		w := float64(c.Weight)
		d := math.Abs(w - weight)
		// Search direction: below 400 prefer lighter, above 500 prefer
		// heavier, 400 and 500 look at each other first.
		switch {
		case weight > 500 && w < weight:
			d += 500
		case weight < 400 && w > weight:
			d += 500
		case weight == 400 && w > 500:
			d += 500
		}
		score += d
		if score < bestScore {
			best, bestScore = c, score
		}
	}
	return best
}

// fontChain is the resolved font list of a style: the matched faces in
// order, then the default fallbacks.
type fontChain struct {
	faces []*FontFace
	chain *onefont.FallbackChain
	// primary is the first available face (CSS Fonts 4 section 5.1).
	primary *FontFace
}

func (f *Fonts) resolve(st *Style) *fontChain {
	key := ""
	for _, n := range st.FontFamily {
		key += n + "\x00"
	}
	key += strconv.FormatFloat(st.FontWeight, 'f', -1, 64) + "|" + strconv.Itoa(int(st.FontStyle)) + "|" + strconv.FormatFloat(st.FontStretch, 'f', -1, 64)
	if c, ok := f.chains[key]; ok {
		return c
	}
	var faces []*FontFace
	seen := map[*FontFace]bool{}
	add := func(ff *FontFace) {
		if ff != nil && !seen[ff] {
			seen[ff] = true
			faces = append(faces, ff)
		}
	}
	for _, n := range st.FontFamily {
		add(matchFace(f.familyFaces(n), st.FontWeight, st.FontStyle, st.FontStretch))
	}
	// Default faces after the author's list: sans-serif, serif, monospace,
	// then every other family in registration order.
	for _, g := range []string{"sans-serif", "serif", "monospace"} {
		add(matchFace(f.familyFaces(g), st.FontWeight, st.FontStyle, st.FontStretch))
	}
	var rest []string
	for k := range f.byName {
		rest = append(rest, k)
	}
	sort.Strings(rest)
	for _, k := range rest {
		add(matchFace(f.byName[k], st.FontWeight, st.FontStyle, st.FontStretch))
	}
	c := &fontChain{faces: faces}
	fonts := make([]onefont.Font, len(faces))
	for i, ff := range faces {
		fonts[i] = ff.Face
	}
	c.chain = onefont.NewFallbackChain(fonts...)
	if len(faces) > 0 {
		c.primary = faces[0]
	}
	if f.chains == nil {
		f.chains = map[string]*fontChain{}
	}
	if len(f.chains) > 4096 {
		f.chains = map[string]*fontChain{}
	}
	f.chains[key] = c
	return c
}

// fontMetrics are the vertical metrics of the primary face at a size, in px.
type fontMetrics struct {
	ascent, descent, lineGap     float64
	xHeight, capHeight           float64
	underlinePos, underlineThick float64
	zeroAdvance                  float64
	spaceAdvance                 float64
}

// metricsFor returns the metrics of the chain's primary face at size px. As
// observed in browsers, ascent and descent are rounded to whole px
// individually and the line gap is rounded too, so "normal" line heights are
// whole numbers.
func (c *fontChain) metrics(size float64) fontMetrics {
	if c.primary == nil {
		return fontMetrics{ascent: size * 0.8, descent: size * 0.2}
	}
	ff := c.primary
	m := ff.m
	asc, desc, gap := float64(m.Ascender), float64(-m.Descender), float64(m.LineGap)
	if m.UseTypoMetrics || (m.Ascender == 0 && m.Descender == 0) {
		if m.TypoAscent != 0 || m.TypoDescent != 0 {
			asc, desc, gap = float64(m.TypoAscent), float64(-m.TypoDescent), float64(m.TypoLineGap)
		} else {
			asc, desc = float64(m.WinAscent), float64(m.WinDescent)
		}
	}
	k := size / ff.upem
	r := fontMetrics{
		ascent:         math.Round(asc * k),
		descent:        math.Round(desc * k),
		lineGap:        math.Round(gap * k),
		xHeight:        float64(m.XHeight) * k,
		capHeight:      float64(m.CapHeight) * k,
		underlinePos:   float64(m.UnderlinePosition) * k,
		underlineThick: float64(m.UnderlineThickness) * k,
	}
	if r.xHeight == 0 {
		r.xHeight = size * 0.5
	}
	g := ff.Face.GlyphIndex('0')
	r.zeroAdvance = float64(ff.Face.Advance(g)) * k
	r.spaceAdvance = float64(ff.Face.Advance(ff.Face.GlyphIndex(' '))) * k
	return r
}
