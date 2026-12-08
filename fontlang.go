package onerender

import "strings"

// parseLangOverride reads font-language-override: normal, or a string of one
// to four characters naming an OpenType language system (CSS Fonts 4
// section 6.14). Tags are case sensitive: "TRK" is Turkish, "trk" names nothing. "" is normal; a value that is not a string is ignored.
func parseLangOverride(v string) string {
	v = trimSpace(v)
	if len(v) < 2 || (v[0] != '"' && v[0] != '\'') || v[len(v)-1] != v[0] {
		return ""
	}
	tag := v[1 : len(v)-1]
	if tag == "" || len(tag) > 4 {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(tag); i++ {
		c := tag[i]
		if c < 0x20 || c > 0x7E {
			return ""
		}
		b.WriteByte(c)
	}
	return b.String()
}

// otLanguages maps the OpenType language system tags authors give to
// font-language-override to the language tags the shaper selects systems by.
var otLanguages = map[string]string{
	"ENG": "en", "DEU": "de", "FRA": "fr", "ESP": "es", "ITA": "it", "NLD": "nl", "PLK": "pl", "PTG": "pt",
	"ROM": "ro", "RUS": "ru", "SVE": "sv", "TRK": "tr", "AZE": "az", "CRT": "crh", "KAZ": "kk", "TAT": "tt",
	"JAN": "ja", "KOR": "ko", "ZHS": "zh-Hans", "ZHT": "zh-Hant", "ZHH": "zh-HK", "ARA": "ar", "FAR": "fa",
	"URD": "ur", "HEB": "he", "THA": "th", "VIT": "vi", "HIN": "hi", "ELL": "el", "BGR": "bg", "SRB": "sr",
	"CAT": "ca", "LTH": "lt", "LVI": "lv", "ISL": "is", "IRI": "ga", "MOL": "mo", "FIN": "fi", "NOR": "nb",
	"DAN": "da", "HUN": "hu", "CSY": "cs", "SKY": "sk", "SLV": "sl", "HRV": "hr", "UKR": "uk",
}

// shapeLanguage returns the language tag text of style st is shaped with: the
// font-language-override system when there is one the shaper knows, else the
// element's language (CSS Fonts 4 section 6.14; HTML lang attribute). An
// override of a system we cannot name still stops the element's language
// from choosing one: the shaper then uses the font's default.
func shapeLanguage(st *Style) string {
	if st.FontLangOverride != "" {
		return otLanguages[st.FontLangOverride]
	}
	if len(st.Lang) > 35 {
		return st.Lang[:35]
	}
	return st.Lang
}
