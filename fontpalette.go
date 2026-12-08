package onerender

import (
	"strconv"
	"strings"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onehtml"
)

// palRule is one @font-palette-values rule for one family (CSS Fonts 4
// section 9.3).
type palRule struct {
	base      string // "", "light", "dark" or a palette index in decimal
	overrides []palOverride
}

type palOverride struct {
	index int
	color Color
}

// palKey names a rule: the dashed name (case-sensitive) and the family
// (ASCII-folded).
func palKey(name, family string) string { return name + "\x00" + asciiLower(family) }

// parsePaletteRule reads the descriptors of an @font-palette-values rule
// and registers it for each family it names. A rule without a family
// registers nothing; a descriptor that does not parse is dropped, and the
// last rule of a name and family replaces earlier ones.
func parsePaletteRule(name string, r onehtml.Rule, into map[string]*palRule) {
	var fams []string
	var rule palRule
	for d := range r.Declarations() {
		v := trimSpace(d.Value)
		switch asciiLower(d.Name) {
		case "font-family":
			fams = fams[:0]
			ok := true
			for _, part := range splitTop(v) {
				fam, good := parseFaceFamily(trimSpace(part))
				if !good {
					ok = false
					break
				}
				fams = append(fams, fam)
			}
			if !ok {
				fams = nil
			}
		case "base-palette":
			switch lv := asciiLower(v); lv {
			case "light", "dark":
				rule.base = lv
			default:
				if n, ok := counterInt(v); ok && n >= 0 {
					rule.base = strconv.Itoa(n)
				}
			}
		case "override-colors":
			var ov []palOverride
			ok := true
			for _, part := range splitTop(v) {
				part = trimSpace(part)
				sp := strings.IndexByte(part, ' ')
				if sp < 0 {
					ok = false
					break
				}
				// The index may be a math function holding spaces; the colour
				// is the last token.
				idxS, colS := trimSpace(part[:sp]), trimSpace(part[sp:])
				if strings.Contains(part, "(") && !strings.HasPrefix(colS, "#") {
					idxS, colS = splitPaletteEntry(part)
				}
				n, good := counterInt(idxS)
				if !good || n < 0 {
					ok = false
					break
				}
				c, good := cssColor(colS, Color{})
				if !good || asciiLower(colS) == "currentcolor" {
					ok = false
					break
				}
				ov = append(ov, palOverride{n, c})
			}
			if ok {
				rule.overrides = ov
			}
		}
	}
	for _, f := range fams {
		cp := rule
		into[palKey(name, f)] = &cp
	}
}

// splitPaletteEntry splits "<integer> <color>" where the integer may be a
// math function: the integer ends at the space after its closing bracket.
func splitPaletteEntry(s string) (string, string) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ' ':
			if depth == 0 {
				return trimSpace(s[:i]), trimSpace(s[i:])
			}
		}
	}
	return s, ""
}

// paletteFace returns the face a run of style st draws with: f itself, or a
// copy that carries the palette font-palette selects (CSS Fonts 4 section
// 9). Only fonts with colour layers and palettes are touched.
func (p *Page) paletteFace(f *FontFace, st *Style) *FontFace {
	if f == nil || f.Face == nil || st.FontPalette == "" || p.fonts == nil || !f.Face.HasTable(onefont.MakeTag("CPAL")) {
		return f
	}
	fs := p.fonts
	key := st.FontPalette + "\x00" + f.Family
	if v, ok := fs.palFaces[faceKeyPair{f, key}]; ok {
		return v
	}
	t := ParseColorTables(f.Face)
	var out *FontFace = f
	if n := t.NumPalettes(); n > 0 {
		base, over := 0, []palOverride(nil)
		choose := func(b string) int {
			switch b {
			case "light":
				if i := t.LightPalette(); i >= 0 {
					return i
				}
			case "dark":
				if i := t.DarkPalette(); i >= 0 {
					return i
				}
			case "":
			default:
				if i, err := strconv.Atoi(b); err == nil && i < n {
					return i
				}
			}
			return 0
		}
		switch st.FontPalette {
		case "light", "dark":
			base = choose(st.FontPalette)
		default:
			if strings.HasPrefix(st.FontPalette, "--") {
				if r := fs.pals[palKey(st.FontPalette, f.Family)]; r != nil {
					base, over = choose(r.base), r.overrides
				}
			}
		}
		if base != 0 || len(over) > 0 {
			cols := append([]Color(nil), t.Palette(base)...)
			for _, o := range over {
				if o.index < len(cols) {
					cols[o.index] = o.color
				}
			}
			v := *f
			v.palette, v.keySet = cols, false
			out = &v
		}
	}
	if fs.palFaces == nil {
		fs.palFaces = map[faceKeyPair]*FontFace{}
	}
	if len(fs.palFaces) < 1024 {
		fs.palFaces[faceKeyPair{f, key}] = out
	}
	return out
}

type faceKeyPair struct {
	f   *FontFace
	key string
}
