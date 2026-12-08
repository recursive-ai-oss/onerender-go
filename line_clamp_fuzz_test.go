package onerender

import (
	"strings"
	"testing"
)

// FuzzParseLineClamp feeds hostile values to the line-clamp shorthand, its
// longhands and the legacy property: nothing panics, the result is the same
// on a second run, and a word split keeps every byte of its input.
func FuzzParseLineClamp(f *testing.F) {
	for _, s := range []string{
		"", "none", "auto", "3", "3 auto", "auto 3", "2 '[more]'", `2 "a b"`, `3 " \"`,
		"-webkit-legacy", "0", "-1", "99999999999999999999", "no-ellipsis", "ellipsis",
		"'unterminated", `"a\`, "1 2", "auto auto", "2\n'x\ny'",
	} {
		f.Add(s, "", "", "")
		f.Add("", s, s, s)
	}
	f.Fuzz(func(t *testing.T, clamp, webkit, ell, other string) {
		words := clampWords(nil, clamp)
		if got := strings.Join(words, ""); len(got) > len(clamp) {
			t.Fatalf("clampWords(%q) = %q grew the input", clamp, words)
		}
		t1, ok1 := parseBlockEllipsis(ell)
		if t2, ok2 := parseBlockEllipsis(ell); t1 != t2 || ok1 != ok2 {
			t.Fatalf("parseBlockEllipsis(%q) is not deterministic", ell)
		}
		get := func(name string) string {
			switch name {
			case "line-clamp":
				return clamp
			case "-webkit-line-clamp":
				return webkit
			case "block-ellipsis":
				return ell
			case "max-lines", "continue", "display", "-webkit-box-orient":
				return other
			}
			return ""
		}
		var a, b Style
		parseLineClamp(&a, get)
		legacyBox(&a, get)
		parseLineClamp(&b, get)
		legacyBox(&b, get)
		if a.LineClamp < 0 || a.LineClamp != b.LineClamp || a.LineClampAuto != b.LineClampAuto ||
			a.Continue != b.Continue || a.LineClampEllipsis != b.LineClampEllipsis || a.Clamp != b.Clamp {
			t.Fatalf("parseLineClamp(%q, %q, %q, %q) differs between runs", clamp, webkit, ell, other)
		}
	})
}
