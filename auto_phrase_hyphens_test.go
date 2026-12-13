package onerender

import "testing"

// word-break: auto-phrase suppresses hyphenation, so soft hyphens and
// automatic hyphenation make no break opportunities (CSS Text 4 section 5.2).
func TestAutoPhraseSuppressesHyphenation(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px Ahem"><div id=a style="width:min-content;word-break:auto-phrase" lang=en>con&shy;sid&shy;era&shy;tion</div>
<div id=b style="width:min-content;word-break:auto-phrase;hyphens:auto" lang=en>consideration</div>
<div id=c style="width:min-content;hyphens:none" lang=en>consideration</div>
<div id=d style="width:min-content" lang=en>con&shy;sid&shy;era&shy;tion</div>`, 600, 400)
	want := rectOf(t, p, "c").W
	for _, id := range []string{"a", "b"} {
		if w := rectOf(t, p, id).W; !near(w, want) {
			t.Errorf("#%s is %v wide, want the unbroken word's %v", id, w, want)
		}
	}
	if w := rectOf(t, p, "d").W; w >= want {
		t.Errorf("soft hyphens without auto-phrase are not break opportunities: %v wide", w)
	}
}
