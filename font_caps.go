package onerender

import (
	"math"
	"recursiveai.org/go/onefont"
	"unicode"
	"unicode/utf8"
)

// FontCaps is the computed font-variant-caps.
type FontCaps uint8

// The font-variant-caps keywords.
const (
	CapsNormal FontCaps = iota
	CapsSmall
	CapsAllSmall
	CapsPetite
	CapsAllPetite
	CapsUnicase
	CapsTitling
)

func parseFontCaps(v string) FontCaps {
	switch asciiLower(trimSpace(v)) {
	case "small-caps":
		return CapsSmall
	case "all-small-caps":
		return CapsAllSmall
	case "petite-caps":
		return CapsPetite
	case "all-petite-caps":
		return CapsAllPetite
	case "unicase":
		return CapsUnicase
	case "titling-caps":
		return CapsTitling
	}
	return CapsNormal
}

// hasGSUBFeature reports whether the face's GSUB table lists a feature, in
// any script or language. The tags are read once per face.
func (ff *FontFace) hasGSUBFeature(tag string) bool {
	if ff.gsubTags == nil {
		ff.gsubTags = map[string]bool{}
		for _, t := range gsubFeatureTags(ff.Face.Table(onefont.TagGSUB)) {
			ff.gsubTags[t] = true
		}
	}
	return ff.gsubTags[tag]
}

// gsubFeatureTags lists the feature tags of a GSUB table (OpenType GSUB
// header and FeatureList); a malformed table lists none.
func gsubFeatureTags(t []byte) []string {
	if len(t) < 10 {
		return nil
	}
	fl := int(t[6])<<8 | int(t[7])
	if fl+2 > len(t) {
		return nil
	}
	n := int(t[fl])<<8 | int(t[fl+1])
	var out []string
	for i := 0; i < n; i++ {
		o := fl + 2 + i*6
		if o+4 > len(t) {
			break
		}
		out = append(out, string(t[o:o+4]))
	}
	return out
}

// syntheticCaps returns how to synthesise the caps variant of a style's text,
// or CapsNormal when the first available font has the OpenType features for
// the variant (they are used instead) or font-synthesis forbids it (CSS
// Fonts 4 section 6.3 and 11.3, font-synthesis-small-caps). Observed in
// browsers: petite capitals are synthesised as small capitals, all-petite as
// all-small, and titling capitals are not synthesised.
func (c *layoutCtx) syntheticCaps(chain *fontChain, st *Style) FontCaps {
	if st.FontNoSynthSmallCaps || chain.primary == nil {
		return CapsNormal
	}
	has := chain.primary.hasGSUBFeature
	switch st.FontCaps {
	case CapsSmall:
		if !has("smcp") {
			return CapsSmall
		}
	case CapsAllSmall:
		if !has("smcp") || !has("c2sc") {
			return CapsAllSmall
		}
	case CapsPetite:
		if !has("pcap") {
			return CapsSmall
		}
	case CapsAllPetite:
		if !has("pcap") || !has("c2pc") {
			return CapsAllSmall
		}
	case CapsUnicase:
		if !has("unic") {
			return CapsUnicase
		}
	}
	return CapsNormal
}

// capsSmall reports whether the character at ps[o] is set as a small capital
// under a synthesised variant: a lowercase letter; for all-small-caps every
// character; for unicase lowercase letters and digits (observed in browsers).
func capsSmall(ps []byte, o int, caps FontCaps) bool {
	r, _ := utf8.DecodeRune(ps[o:])
	switch caps {
	case CapsAllSmall:
		return true
	case CapsUnicase:
		return unicode.ToUpper(r) != r || unicode.IsDigit(r)
	}
	return unicode.ToUpper(r) != r
}

// capsFeatureTags are the OpenType feature tags font-variant-caps turns on;
// they are left out when the variant is synthesised instead.
var capsFeatureTags = [...]string{"smcp", "c2sc", "pcap", "c2pc", "unic"}

// dropCapsFeatures returns feats without the caps features.
func dropCapsFeatures(feats []onefont.Feature) []onefont.Feature {
	var out []onefont.Feature
	for _, f := range feats {
		keep := true
		for _, t := range capsFeatureTags {
			if f.Tag == onefont.MakeTag(t) {
				keep = false
			}
		}
		if keep {
			out = append(out, f)
		}
	}
	return out
}

// smallCapsSize is the size synthetic small capitals are set in: 0.7 of the
// font size (CSS Fonts 4 section 6.3 leaves it to the user agent).
func smallCapsSize(size float64) float64 { return math.Round(float64(size * 0.7)) }

// fontSynthesis reads font-synthesis and its longhands (CSS Fonts 4 section
// 11.3): the shorthand lists what may be synthesised, and a longhand set to
// none turns its kind off as well. The cascade does not expand the shorthand,
// so it is read here.
func fontSynthesis(get func(string) string) (noWeight, noStyle, noSmallCaps bool) {
	if v := asciiLower(trimSpace(get("font-synthesis"))); v != "" {
		noWeight, noStyle, noSmallCaps = true, true, true
		for _, w := range splitTokens(v) {
			switch w {
			case "weight":
				noWeight = false
			case "style":
				noStyle = false
			case "small-caps":
				noSmallCaps = false
			}
		}
		if v == "none" {
			noWeight, noStyle, noSmallCaps = true, true, true
		}
	}
	return noWeight || get("font-synthesis-weight") == "none",
		noStyle || get("font-synthesis-style") == "none",
		noSmallCaps || get("font-synthesis-small-caps") == "none"
}

// variantGroups maps the keywords of the font-variant shorthand (CSS Fonts 4
// section 6.12) to the longhand each belongs to.
var variantGroups = map[string]string{
	"common-ligatures": "ligatures", "no-common-ligatures": "ligatures", "discretionary-ligatures": "ligatures",
	"no-discretionary-ligatures": "ligatures", "historical-ligatures": "ligatures", "no-historical-ligatures": "ligatures",
	"contextual": "ligatures", "no-contextual": "ligatures",
	"small-caps": "caps", "all-small-caps": "caps", "petite-caps": "caps", "all-petite-caps": "caps", "unicase": "caps", "titling-caps": "caps",
	"lining-nums": "numeric", "oldstyle-nums": "numeric", "proportional-nums": "numeric", "tabular-nums": "numeric",
	"diagonal-fractions": "numeric", "stacked-fractions": "numeric", "ordinal": "numeric", "slashed-zero": "numeric",
	"jis78": "east-asian", "jis83": "east-asian", "jis90": "east-asian", "jis04": "east-asian", "simplified": "east-asian",
	"traditional": "east-asian", "full-width": "east-asian", "proportional-width": "east-asian", "ruby": "east-asian",
	"sub": "position", "super": "position",
}

// fontVariantGet wraps a value getter so that the font-variant-* longhands
// also read the font-variant shorthand, which the cascade leaves unexpanded:
// a longhand with its own value wins, otherwise the shorthand's keywords for
// that longhand apply. The shorthand none means no ligatures.
func fontVariantGet(get func(string) string) func(string) string {
	sh := asciiLower(trimSpace(get("font-variant")))
	if sh == "" || sh == "normal" {
		return get
	}
	return func(name string) string {
		v := get(name)
		const pre = "font-variant-"
		if len(name) <= len(pre) || name[:len(pre)] != pre || (v != "" && v != "normal") {
			return v
		}
		group := name[len(pre):]
		if sh == "none" {
			if group == "ligatures" {
				return "none"
			}
			return v
		}
		var out string
		for _, w := range splitTokens(sh) {
			if variantGroups[w] == group {
				if out != "" {
					out += " "
				}
				out += w
			}
		}
		if out == "" {
			return v
		}
		return out
	}
}
