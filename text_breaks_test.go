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

// With keep-all and overflow-wrap: normal an over-long run of ideographs is
// still cut where word-break: normal would cut, rather than overflowing
// (CSS Text 3 section 5.2).
func TestKeepAllCutsLongIdeographRun(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px Ahem"><div id=one style="width:max-content">&#x6587;</div>`+
		`<div id=k style="width:max-content"><div id=kk style="word-break:keep-all;width:0">&#x6587;&#x6587;&#x6587;&#x6587;</div></div>`, 400, 300)
	if one, kk := rectOf(t, p, "one"), rectOf(t, p, "kk"); !near(kk.H, 4*one.H) {
		t.Errorf("height %v, want four lines of %v", kk.H, one.H)
	}
}
