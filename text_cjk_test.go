package onerender

import "testing"

func TestTrimAllLeavesInnerMarksAlone(t *testing.T) {
	// CSS Text 4 section 8.5.1: trim-all trims a mark at the edge of the text
	// and marks beside other punctuation; an isolated mark inside is kept.
	ps := []byte("あ「あ」。あ")
	at := func(sub string) int {
		for i := range ps {
			if len(ps[i:]) >= len(sub) && string(ps[i:i+len(sub)]) == sub {
				return i
			}
		}
		t.Fatalf("no %q", sub)
		return 0
	}
	if trimHalf(ps, at("「"), TextSpacingTrimAll) {
		t.Error("an isolated opening mark was trimmed")
	}
	if !trimHalf(ps, at("」"), TextSpacingTrimAll) {
		t.Error("a closing mark before another was not trimmed")
	}
	if !trimHalf([]byte("「あ"), 0, TextSpacingTrimAll) {
		t.Error("an opening mark at the start was not trimmed")
	}
	if trimHalf([]byte("「あ"), 0, TextSpacingTrimNormal) {
		t.Error("normal trimmed at the start")
	}
}

func TestBreakSpacesWrapsAfterIdeographicSpace(t *testing.T) {
	// CSS Text 3 section 5.1: with break-spaces a preserved space is a
	// wrap opportunity after it, the ideographic space included.
	p := newTestPage(t, `<style>div{font:20px/1 Liberation Sans;width:1px;white-space:break-spaces}</style><div><span id=s>&#x3000;&#x3000;&#x3000;</span></div>`, 300, 200)
	if n := len(p.Rects(byID(t, p, "s"))); n != 3 {
		t.Errorf("lines = %d, want 3", n)
	}
}
