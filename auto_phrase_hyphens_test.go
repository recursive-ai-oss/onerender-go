package onerender

import "testing"

// word-break: auto-phrase leaves soft hyphens out of the min-content width,
// yet a line narrower than the word still breaks at them (CSS Text 4 section 5.2).
func TestAutoPhraseMinContentIgnoresHyphens(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px Ahem"><div id=a style="width:min-content;word-break:auto-phrase" lang=en>con&shy;sid&shy;era&shy;tion</div>
<div id=b style="width:min-content" lang=en>con&shy;sid&shy;era&shy;tion</div>
<div id=c style="width:0;word-break:auto-phrase" lang=en>con&shy;sid&shy;era&shy;tion</div>
<div id=d style="width:min-content;hyphens:none" lang=en>consideration</div>`, 600, 400)
	want := rectOf(t, p, "d").W
	if w := rectOf(t, p, "a").W; !near(w, want) {
		t.Errorf("auto-phrase min-content %v, want the whole word's %v", w, want)
	}
	if w := rectOf(t, p, "b").W; w >= want {
		t.Errorf("without auto-phrase soft hyphens still shorten min-content: %v", w)
	}
	if h := rectOf(t, p, "c").H; h < 3*20 {
		t.Errorf("zero width auto-phrase text stays on %v px: not broken at the hyphens", h)
	}
}
