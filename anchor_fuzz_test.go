package onerender

import (
	"html"
	"strings"
	"testing"
)

// FuzzAnchorValues feeds hostile values to the position-area, position-try and
// anchor() parsers and to a whole page that uses them: nothing panics or
// hangs, parsing is deterministic and page layout is stable on a second run.
func FuzzAnchorValues(f *testing.F) {
	for _, s := range []string{
		"", "none", "top center", "span-all", "bottom span-all", "x-start y-end", "self-start block-end",
		"flip-block flip-inline", "--a flip-start, --b", "flip-x, top left", "--a --b", "normal", "auto", "match-parent",
		"anchor(top)", "anchor(--a left, 3px)", "anchor(anchor(top))", "anchor-size(width)", "calc(anchor-size(--x height) + 1px)",
		"anchor(", "anchor(((((", "anchor(--a 50%, anchor(--b 20%, anchor(--c right)))", "top top", "left right", "--", "-\\",
		"no-overflow", "anchors-valid", "always", "most-width", "normal most-height",
	} {
		f.Add(s, s, s)
	}
	f.Fuzz(func(t *testing.T, area, try, val string) {
		a1 := parsePositionArea(area)
		if a2 := parsePositionArea(area); a1 != a2 {
			t.Fatalf("parsePositionArea(%q) is not deterministic", area)
		}
		if a1.set {
			_ = a1.tracks(WritingModeHorizontalTb, DirectionLTR, WritingModeHorizontalTb, DirectionRTL, WritingModeHorizontalTb)
			_ = a1.tracks(WritingModeVerticalRl, DirectionRTL, WritingModeVerticalLr, DirectionLTR, WritingModeVerticalRl)
		}
		if n1, n2 := len(parseTryFallbacks(try)), len(parseTryFallbacks(try)); n1 != n2 || n1 > 65 {
			t.Fatalf("parseTryFallbacks(%q): %d then %d entries", try, n1, n2)
		}
		_ = parseTryOrder(try)
		_ = parsePositionVisibility(try)
		_ = parsePositionAnchor(val)
		_ = hasAnchorFn(val)
		if len(area)+len(try)+len(val) > 400 || strings.ContainsAny(area+try+val, "<>\x00") {
			return
		}
		q := func(s string) string { return html.EscapeString(strings.ReplaceAll(s, ";", " ")) }
		src := `<body style="margin:0;font:16px/1 Ahem"><div style="position:relative;width:200px;height:200px">` +
			`<div style="position:absolute;left:50px;top:50px;width:30px;height:20px;anchor-name:--a"></div>` +
			`<div id=t style="position:absolute;position-anchor:--a;width:10px;height:10px;position-area:` + q(area) +
			`;position-try-fallbacks:` + q(try) + `;position-visibility:` + q(try) + `;left:` + q(val) + `;top:` + q(val) + `"></div></div></body>`
		r1 := rectOf(t, newTestPage(t, src, 300, 300), "t")
		if r2 := rectOf(t, newTestPage(t, src, 300, 300), "t"); r1 != r2 {
			t.Fatalf("layout is not deterministic: %v then %v", r1, r2)
		}
	})
}
