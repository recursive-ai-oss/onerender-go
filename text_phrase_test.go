package onerender

import "testing"

func TestPhraseBoundary(t *testing.T) {
	for _, c := range []struct {
		prev, next rune
		want       bool
	}{
		{'へ', '行', true},  // particle, then a content word
		{'い', 'ド', true},  // ending, then katakana
		{'行', 'き', false}, // okurigana stays with its stem
		{'東', '京', false}, // one word
		{'ブ', 'を', false}, // a particle stays with the word before it
		{'し', 'ー', false}, // a prolonged sound mark continues a word
		{'a', '行', false}, // only hiragana ends a phrase
		{'い', 'ド', true},
	} {
		if got := phraseBoundary(c.prev, c.next); got != c.want {
			t.Errorf("phraseBoundary(%q, %q) = %v, want %v", c.prev, c.next, got, c.want)
		}
	}
}

// word-break: auto-phrase moves a phrase that would not fit the line to the
// next one whole, where keep-all falls back to cutting anywhere (CSS Text 4
// section 5.2).
func TestAutoPhraseBreaksBetweenPhrases(t *testing.T) {
	startY := func(wb string) float64 {
		p := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:16px/1 Ahem"><div lang=ja style="width:112px;word-break:`+wb+`">東京へ<span id=s>行</span>きましょう。</div>`, 400, 200)
		return rectOf(t, p, "s").Y
	}
	if y := startY("auto-phrase"); !near(y, 16) {
		t.Errorf("auto-phrase: the phrase starts at y=%v, want the second line (16)", y)
	}
	if y := startY("keep-all"); !near(y, 0) {
		t.Errorf("keep-all: y=%v, want the first line (0)", y)
	}
}
