package onerender

import "testing"

// The wave dash and the double hyphen are non-starters: a line does not start
// with them in auto or strict line breaking; normal and loose let it
// (CSS Text 3 section 5.3).
func TestWaveDashStaysWithWhatPrecedesIt(t *testing.T) {
	text := "\u4e2d\u301c\u4e2d\u30a0"
	for _, mode := range []LineBreak{LineBreakAuto, LineBreakStrict} {
		if got := tailorFor(text, breakKey{mode: mode}); got != text {
			t.Errorf("mode %v: dashes were made breakable: %q", mode, got)
		}
	}
	if got := tailorFor(text, breakKey{mode: LineBreakNormal}); got == text {
		t.Error("normal must allow breaks before the dashes")
	}
}

// With keep-all and overflow-wrap: normal an over-long chunk may only be cut
// between ideographs, the boundaries word-break: normal has (CSS Text 3
// section 5.2).
func TestKeepAllRelaxedCutsOnlyBetweenIdeographs(t *testing.T) {
	pa := &para{ps: []byte("\u6587\u6587a"), items: []item{{kind: itText, st: &Style{WordBreak: WordBreakKeepAll}}}}
	at := &atom{item: 0}
	if !cutAllowed(pa, at, 3) {
		t.Error("a cut between two ideographs must be allowed")
	}
	if cutAllowed(pa, at, 6) {
		t.Error("a cut between an ideograph and a Latin letter must not be")
	}
	pa.items[0].st = &Style{WordBreak: WordBreakKeepAll, OverflowWrap: OverflowWrapAnywhere}
	if !cutAllowed(pa, at, 6) {
		t.Error("overflow-wrap: anywhere cuts anywhere")
	}
}
