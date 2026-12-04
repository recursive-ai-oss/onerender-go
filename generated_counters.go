package onerender

import (
	"strconv"
	"strings"
	"unicode"
)

// Counter styles (CSS Counter Styles 3): the predefined styles list markers
// and counter() use.

type counterSystem uint8

const (
	csNumeric counterSystem = iota
	csAlphabetic
	csAdditive
)

type additiveTerm struct {
	w int
	s string
}

type counterStyleDef struct {
	system   counterSystem
	digits   []string       // numeric and alphabetic symbols
	additive []additiveTerm // additive weights, largest first
	// lo and hi bound the values the style represents; others fall back to
	// decimal.
	lo, hi int
	// neg is the sign written before negative numbers of a numeric style.
	suffix string // the marker suffix
}

func runes(s string) []string {
	out := make([]string, 0, len(s))
	for _, r := range s {
		out = append(out, string(r))
	}
	return out
}

var counterStyles = map[string]*counterStyleDef{
	"decimal":        {system: csNumeric, digits: runes("0123456789"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"arabic-indic":   {system: csNumeric, digits: runes("٠١٢٣٤٥٦٧٨٩"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"persian":        {system: csNumeric, digits: runes("۰۱۲۳۴۵۶۷۸۹"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"devanagari":     {system: csNumeric, digits: runes("०१२३४५६७८९"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"bengali":        {system: csNumeric, digits: runes("০১২৩৪৫৬৭৮৯"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"gujarati":       {system: csNumeric, digits: runes("૦૧૨૩૪૫૬૭૮૯"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"gurmukhi":       {system: csNumeric, digits: runes("੦੧੨੩੪੫੬੭੮੯"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"kannada":        {system: csNumeric, digits: runes("೦೧೨೩೪೫೬೭೮೯"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"khmer":          {system: csNumeric, digits: runes("០១២៣៤៥៦៧៨៩"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"lao":            {system: csNumeric, digits: runes("໐໑໒໓໔໕໖໗໘໙"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"malayalam":      {system: csNumeric, digits: runes("൦൧൨൩൪൫൬൭൮൯"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"myanmar":        {system: csNumeric, digits: runes("၀၁၂၃၄၅၆၇၈၉"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"oriya":          {system: csNumeric, digits: runes("୦୧୨୩୪୫୬୭୮୯"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"tamil":          {system: csNumeric, digits: runes("௦௧௨௩௪௫௬௭௮௯"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"telugu":         {system: csNumeric, digits: runes("౦౧౨౩౪౫౬౭౮౯"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"thai":           {system: csNumeric, digits: runes("๐๑๒๓๔๕๖๗๘๙"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"tibetan":        {system: csNumeric, digits: runes("༠༡༢༣༤༥༦༧༨༩"), lo: -1 << 40, hi: 1 << 40, suffix: ". "},
	"cjk-decimal":    {system: csNumeric, digits: runes("〇一二三四五六七八九"), lo: -1 << 40, hi: 1 << 40, suffix: "、"},
	"lower-alpha":    {system: csAlphabetic, digits: runes("abcdefghijklmnopqrstuvwxyz"), lo: 1, hi: 1 << 40, suffix: ". "},
	"upper-alpha":    {system: csAlphabetic, digits: runes("ABCDEFGHIJKLMNOPQRSTUVWXYZ"), lo: 1, hi: 1 << 40, suffix: ". "},
	"lower-greek":    {system: csAlphabetic, digits: runes("αβγδεζηθικλμνξοπρστυφχψω"), lo: 1, hi: 1 << 40, suffix: ". "},
	"hiragana":       {system: csAlphabetic, digits: runes("あいうえおかきくけこさしすせそたちつてとなにぬねのはひふへほまみむめもやゆよらりるれろわゐゑをん"), lo: 1, hi: 1 << 40, suffix: "、"},
	"katakana":       {system: csAlphabetic, digits: runes("アイウエオカキクケコサシスセソタチツテトナニヌネノハヒフヘホマミムメモヤユヨラリルレロワヰヱヲン"), lo: 1, hi: 1 << 40, suffix: "、"},
	"hiragana-iroha": {system: csAlphabetic, digits: runes("いろはにほへとちりぬるをわかよたれそつねならむうゐのおくやまけふこえてあさきゆめみしゑひもせす"), lo: 1, hi: 1 << 40, suffix: "、"},
	"katakana-iroha": {system: csAlphabetic, digits: runes("イロハニホヘトチリヌルヲワカヨタレソツネナラムウヰノオクヤマケフコエテアサキユメミシヱヒモセス"), lo: 1, hi: 1 << 40, suffix: "、"},
	"lower-roman":    {system: csAdditive, additive: romanTerms(false), lo: 1, hi: 3999, suffix: ". "},
	"upper-roman":    {system: csAdditive, additive: romanTerms(true), lo: 1, hi: 3999, suffix: ". "},
	"georgian": {system: csAdditive, lo: 1, hi: 19999, suffix: ". ", additive: []additiveTerm{
		{10000, "ჵ"}, {9000, "ჰ"}, {8000, "ჯ"}, {7000, "ჴ"}, {6000, "ხ"}, {5000, "ჭ"}, {4000, "წ"}, {3000, "ძ"}, {2000, "ც"}, {1000, "ჩ"},
		{900, "შ"}, {800, "ყ"}, {700, "ღ"}, {600, "ქ"}, {500, "ფ"}, {400, "ჳ"}, {300, "ტ"}, {200, "ს"}, {100, "რ"},
		{90, "ჟ"}, {80, "პ"}, {70, "ო"}, {60, "ჲ"}, {50, "ნ"}, {40, "მ"}, {30, "ლ"}, {20, "კ"}, {10, "ი"},
		{9, "თ"}, {8, "ჱ"}, {7, "ზ"}, {6, "ვ"}, {5, "ე"}, {4, "დ"}, {3, "გ"}, {2, "ბ"}, {1, "ა"}}},
	"armenian": {system: csAdditive, lo: 1, hi: 9999, suffix: ". ", additive: armenianTerms(true)},
	"hebrew": {system: csAdditive, lo: 1, hi: 10999, suffix: ". ", additive: []additiveTerm{
		{10000, "י׳"}, {9000, "ט׳"}, {8000, "ח׳"}, {7000, "ז׳"}, {6000, "ו׳"}, {5000, "ה׳"}, {4000, "ד׳"}, {3000, "ג׳"}, {2000, "ב׳"}, {1000, "א׳"},
		{400, "ת"}, {300, "ש"}, {200, "ר"}, {100, "ק"}, {90, "צ"}, {80, "פ"}, {70, "ע"}, {60, "ס"}, {50, "נ"}, {40, "מ"}, {30, "ל"}, {20, "כ"}, {19, "יט"}, {18, "יח"},
		{17, "יז"}, {16, "טז"}, {15, "טו"}, {10, "י"}, {9, "ט"}, {8, "ח"}, {7, "ז"}, {6, "ו"}, {5, "ה"}, {4, "ד"}, {3, "ג"}, {2, "ב"}, {1, "א"}}},
	"cjk-ideographic": {system: csAdditive, lo: 0, hi: 9999, suffix: "、", additive: cjkTerms()},
}

func romanTerms(upper bool) []additiveTerm {
	t := []additiveTerm{{1000, "m"}, {900, "cm"}, {500, "d"}, {400, "cd"}, {100, "c"}, {90, "xc"}, {50, "l"}, {40, "xl"}, {10, "x"}, {9, "ix"}, {5, "v"}, {4, "iv"}, {1, "i"}}
	if upper {
		for i := range t {
			t[i].s = strings.Map(unicode.ToUpper, t[i].s)
		}
	}
	return t
}

func armenianTerms(upper bool) []additiveTerm {
	return []additiveTerm{
		{9000, "Ք"}, {8000, "Փ"}, {7000, "Ւ"}, {6000, "Ց"}, {5000, "Ր"}, {4000, "Տ"}, {3000, "Վ"}, {2000, "Ս"}, {1000, "Ռ"},
		{900, "Ջ"}, {800, "Պ"}, {700, "Չ"}, {600, "Ո"}, {500, "Շ"}, {400, "Ն"}, {300, "Յ"}, {200, "Մ"}, {100, "Ճ"},
		{90, "Ղ"}, {80, "Ձ"}, {70, "Հ"}, {60, "Կ"}, {50, "Ծ"}, {40, "Խ"}, {30, "Լ"}, {20, "Ի"}, {10, "Ժ"},
		{9, "Թ"}, {8, "Ը"}, {7, "Է"}, {6, "Զ"}, {5, "Ե"}, {4, "Դ"}, {3, "Գ"}, {2, "Բ"}, {1, "Ա"}}
}

func init() {
	counterStyles["lower-latin"] = counterStyles["lower-alpha"]
	counterStyles["upper-latin"] = counterStyles["upper-alpha"]
	counterStyles["upper-armenian"] = counterStyles["armenian"]
	counterStyles["simp-chinese-informal"] = counterStyles["cjk-ideographic"]
	counterStyles["trad-chinese-informal"] = counterStyles["cjk-ideographic"]
	la := &counterStyleDef{system: csAdditive, lo: 1, hi: 9999, suffix: ". ", additive: armenianTerms(false)}
	for i := range la.additive {
		la.additive[i].s = strings.Map(unicode.ToLower, la.additive[i].s)
	}
	counterStyles["lower-armenian"] = la
}

// symbolMarkers are the list styles drawn as a shape rather than as text.
func isSymbolStyle(name string) bool {
	switch name {
	case "disc", "circle", "square", "disclosure-open", "disclosure-closed":
		return true
	}
	return false
}

// counterValueText writes a counter value in a predefined style, falling back
// to decimal outside the style's range or for unknown styles (CSS Counter
// Styles 3 section 2: fallback). ok is false for the style none. Styles the
// document defines with @counter-style go through [counterStyleSet.text].
func counterValueText(n int, style string) (text string, ok bool) {
	style = asciiLower(style)
	if style == "none" {
		return "", false
	}
	if t, ok := predefinedRepr(n, style); ok {
		return t, true
	}
	return decimalText(n), true
}

// predefinedRepr writes n in a predefined style; ok is false when the style
// is not predefined or cannot represent n.
func predefinedRepr(n int, style string) (text string, ok bool) {
	switch style {
	case "none":
		return "", false
	case "disc":
		return "\u2022", true
	case "circle":
		return "\u25E6", true
	case "square":
		return "\u25AA", true
	case "disclosure-open":
		return "\u25BE", true
	case "disclosure-closed":
		return "\u25B8", true
	case "decimal-leading-zero":
		a := n
		if a < 0 {
			a = -a
		}
		s := strconv.Itoa(a)
		if a < 10 {
			s = "0" + s
		}
		if n < 0 {
			s = "-" + s
		}
		return s, true
	}
	def := counterStyles[style]
	if def == nil || n < def.lo || n > def.hi {
		return "", false
	}
	switch def.system {
	case csNumeric:
		a := n
		if a < 0 {
			a = -a
		}
		var out []string
		base := len(def.digits)
		if a == 0 {
			out = append(out, def.digits[0])
		}
		for a > 0 {
			out = append(out, def.digits[a%base])
			a /= base
		}
		var b strings.Builder
		if n < 0 {
			b.WriteByte('-')
		}
		for i := len(out) - 1; i >= 0; i-- {
			b.WriteString(out[i])
		}
		return b.String(), true
	case csAlphabetic:
		base := len(def.digits)
		var out []string
		for a := n; a > 0 && len(out) < 64; {
			a--
			out = append(out, def.digits[a%base])
			a /= base
		}
		var b strings.Builder
		for i := len(out) - 1; i >= 0; i-- {
			b.WriteString(out[i])
		}
		return b.String(), true
	}
	// additive
	if n == 0 {
		for _, t := range def.additive {
			if t.w == 0 {
				return t.s, true
			}
		}
		return "", false
	}
	var b strings.Builder
	rest := n
	for _, t := range def.additive {
		if t.w <= 0 || rest <= 0 {
			continue
		}
		for rest >= t.w {
			b.WriteString(t.s)
			rest -= t.w
		}
	}
	if rest != 0 {
		return "", false
	}
	return b.String(), true
}

func decimalText(n int) string { return strconv.Itoa(n) }

// markerSuffix is what follows the counter in a list marker.
func markerSuffix(style string) string {
	if isSymbolStyle(style) {
		// Bullets and disclosure triangles are followed by one space (CSS
		// Counter Styles 3 section 6.1).
		return " "
	}
	if def := counterStyles[style]; def != nil {
		return def.suffix
	}
	if style == "decimal-leading-zero" {
		return ". "
	}
	return ". "
}

// cjkTerms are the weights of the informal Chinese numbering: nine
// thousands, hundreds and tens, then the digits, with 10 written alone.
func cjkTerms() []additiveTerm {
	digit := []string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
	var t []additiveTerm
	for _, p := range []struct {
		w int
		s string
	}{{1000, "千"}, {100, "百"}, {10, "十"}} {
		for d := 9; d >= 1; d-- {
			if p.w == 10 && d == 1 {
				t = append(t, additiveTerm{10, "十"})
				continue
			}
			t = append(t, additiveTerm{d * p.w, digit[d] + p.s})
		}
	}
	for d := 9; d >= 0; d-- {
		t = append(t, additiveTerm{d, digit[d]})
	}
	return t
}
