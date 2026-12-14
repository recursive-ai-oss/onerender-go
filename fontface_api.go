package onerender

import (
	"fmt"
	"math"
	"strings"
)

// The document's font faces as script sees them in document.fonts (CSS Font
// Loading 3): the @font-face rules of the page with their descriptors and
// load status, loading by family and text, the check of whether text would
// show in loaded faces, and the changes since the last look.

// FontFaceStatus is the load status of a document font face.
type FontFaceStatus uint8

// The statuses. The page loads synchronously through its resolver, so a face
// is never seen mid-load.
const (
	// FontFaceUnloaded: no style has needed the face yet and nothing asked for
	// it.
	FontFaceUnloaded FontFaceStatus = iota
	// FontFaceLoaded: the font data was found and read.
	FontFaceLoaded
	// FontFaceError: none of the face's sources could be loaded.
	FontFaceError
)

// String names the status as the FontFace status attribute does.
func (s FontFaceStatus) String() string {
	switch s {
	case FontFaceLoaded:
		return "loaded"
	case FontFaceError:
		return "error"
	}
	return "unloaded"
}

// DocumentFont describes one @font-face rule of the document as a FontFace
// object does: descriptors as text, "normal" or the initial value where the
// rule gave none.
type DocumentFont struct {
	Family, Style, Weight, Stretch string
	// UnicodeRange is canonical: upper-case hex without leading zeros,
	// "U+41-5A"; "U+0-10FFFF" when the rule has none.
	UnicodeRange string
	// Display is the font-display descriptor, "auto" by default.
	Display string
	// FeatureSettings and VariationSettings are as the rule wrote them, or
	// "normal".
	FeatureSettings, VariationSettings string
	Status                             FontFaceStatus
}

// ID names the face by its family, weight, style and unicode range
// ("Kit Serif#400#normal#U+41-5A"), which tells faces of a family apart.
func (f DocumentFont) ID() string {
	return f.Family + "#" + f.Weight + "#" + f.Style + "#" + f.UnicodeRange
}

func (d *docFace) describe() DocumentFont {
	or := func(v, def string) string {
		if v == "" {
			return def
		}
		return v
	}
	f := DocumentFont{
		Family: or(d.raw.family, d.family), Style: or(d.raw.style, "normal"), Weight: or(d.raw.weight, "normal"),
		Stretch: or(d.raw.stretch, "normal"), Display: or(d.raw.display, "auto"),
		FeatureSettings: or(d.raw.features, "normal"), VariationSettings: or(d.raw.vars, "normal"),
		UnicodeRange: "U+0-10FFFF",
	}
	if len(d.ranges) > 0 {
		parts := make([]string, len(d.ranges))
		for i, r := range d.ranges {
			if r.lo == r.hi {
				parts[i] = fmt.Sprintf("U+%X", r.lo)
			} else {
				parts[i] = fmt.Sprintf("U+%X-%X", r.lo, r.hi)
			}
		}
		f.UnicodeRange = strings.Join(parts, ", ")
	}
	switch {
	case d.state == 1 && (d.used || d.forced):
		f.Status = FontFaceLoaded
	case d.state == 2:
		f.Status = FontFaceError
	}
	return f
}

// DocumentFonts lists the document's @font-face rules in document order with
// their load status, as document.fonts iterates them. The page is laid out
// first, which loads the faces its text uses.
func (p *Page) DocumentFonts() []DocumentFont {
	p.Layout()
	if p.fonts == nil {
		return nil
	}
	out := make([]DocumentFont, len(p.fonts.doc))
	for i, d := range p.fonts.doc {
		out[i] = d.describe()
	}
	return out
}

// fontFaceGroups returns the faces of a family that a request for the
// default font (normal weight, style and stretch) would use: the faces that
// share the descriptors of the best-matching one (CSS Fonts 4 section 5.2).
func (p *Page) fontFaceGroup(family string) []*docFace {
	p.Layout()
	if p.fonts == nil {
		return nil
	}
	fam := asciiLower(trimSpace(strings.Trim(trimSpace(family), "\"'")))
	faces := p.fonts.docBy[fam]
	var best *docFace
	var bestKey [3]float64
	for _, d := range faces {
		// stretch: nearest at or below 100%, else above; style: normal first;
		// weight: 400, then 500, then lighter, then bolder.
		key := [3]float64{faceStretchDistance(d), 0, faceWeightDistance(d)}
		if d.style != FontStyleNormal {
			key[1] = 1
		}
		if best == nil || key[0] < bestKey[0] || key[0] == bestKey[0] && (key[1] < bestKey[1] || key[1] == bestKey[1] && key[2] < bestKey[2]) {
			best, bestKey = d, key
		}
	}
	if best == nil {
		return nil
	}
	var out []*docFace
	for _, d := range faces {
		if d.wMin == best.wMin && d.wMax == best.wMax && d.sMin == best.sMin && d.sMax == best.sMax && d.style == best.style {
			out = append(out, d)
		}
	}
	return out
}

func faceStretchDistance(d *docFace) float64 {
	if d.sMin <= 100 && d.sMax >= 100 {
		return 0
	}
	if d.sMax < 100 {
		return 100 - d.sMax
	}
	return 1000 + d.sMin - 100
}

func faceWeightDistance(d *docFace) float64 {
	if d.wMin <= 400 && d.wMax >= 400 {
		return 0
	}
	if d.wMin > 400 && d.wMin <= 500 {
		return d.wMin - 400
	}
	if d.wMax < 400 {
		return 1000 + 400 - d.wMax
	}
	return 2000 + math.Abs(d.wMin-400)
}

func faceCovers(d *docFace, text string) bool {
	if len(d.ranges) == 0 {
		return text != ""
	}
	for _, r := range text {
		if rangesContain(d.ranges, r) {
			return true
		}
	}
	return false
}

// LoadDocumentFonts loads the faces of a family that text needs for the
// default font (normal weight, style and stretch), as document.fonts.load
// does: the faces that share the best-matching descriptors and whose unicode
// range covers a character of text. It returns those faces with their
// status afterwards; a face whose sources all fail has FontFaceError. An
// unknown family loads nothing.
func (p *Page) LoadDocumentFonts(family, text string) []DocumentFont {
	var out []DocumentFont
	for _, d := range p.fontFaceGroup(family) {
		if !faceCovers(d, text) {
			continue
		}
		d.load(p.fonts)
		d.forced = true
		out = append(out, d.describe())
	}
	return out
}

// CheckDocumentFonts reports whether text would show in faces that are loaded,
// as document.fonts.check does: false when a face the text needs for the
// default font of the family is not loaded yet, true when every one is, or
// none is needed (an unknown family, characters outside every unicode range).
func (p *Page) CheckDocumentFonts(family, text string) bool {
	for _, d := range p.fontFaceGroup(family) {
		if faceCovers(d, text) && !(d.state == 1 && (d.used || d.forced)) {
			return false
		}
	}
	return true
}

// DocumentFontChangeKind says what changed about a face since the last look.
type DocumentFontChangeKind uint8

// The kinds of change.
const (
	// FontFaceAdded: the face was not there at the last look.
	FontFaceAdded DocumentFontChangeKind = iota
	// FontFaceRemoved: the face is gone.
	FontFaceRemoved
	// FontFaceStatusChanged: the face's status is not what it was.
	FontFaceStatusChanged
)

// DocumentFontChange is one change reported by [Page.DocumentFontChanges].
type DocumentFontChange struct {
	Kind DocumentFontChangeKind
	// Font is the face as it is now (as it was, for FontFaceRemoved).
	Font DocumentFont
}

// DocumentFontChanges reports the faces added to or removed from the document
// and the faces whose status changed since the last call (the first call
// reports every face as added), then takes this state as the new baseline. Faces
// are told apart by [DocumentFont.ID]; the changes come in document order,
// removals last.
func (p *Page) DocumentFontChanges() []DocumentFontChange {
	cur := p.DocumentFonts()
	prev := p.fontSeen
	var out []DocumentFontChange
	now := make(map[string]FontFaceStatus, len(cur))
	for _, f := range cur {
		id := f.ID()
		now[id] = f.Status
		switch st, had := prev[id]; {
		case !had:
			out = append(out, DocumentFontChange{FontFaceAdded, f})
		case st != f.Status:
			out = append(out, DocumentFontChange{FontFaceStatusChanged, f})
		}
	}
	for _, f := range p.fontSeenList {
		if _, ok := now[f.ID()]; !ok {
			out = append(out, DocumentFontChange{FontFaceRemoved, f})
		}
	}
	p.fontSeen, p.fontSeenList = now, cur
	return out
}
