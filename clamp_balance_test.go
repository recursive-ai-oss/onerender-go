package onerender

import (
	"strings"
	"testing"
)

func allText(l *DisplayList) string {
	texts, _ := glyphRunTexts(l)
	return strings.Join(texts, "|")
}

// A line-clamp container balances the lines it keeps: the greedy clamp keeps
// two lines, balancing the text of those moves the 4 down, the second line no
// longer fits the height, and the clamp is made again on the balanced lines
// (CSS Overflow 4 section 5; CSS Text 4 section 5.2).
func TestLineClampReclampsAfterBalance(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><style>.c{line-clamp:auto;font-family:monospace;width:9.1ch;line-height:1;max-height:3lh;text-wrap:balance}span{font-size:2em}</style><div class=c>1 2 <span>3</span> <span>4</span> 5 6 <span>999</span></div>`)
	got := allText(l)
	if strings.Contains(got, "4") || strings.Contains(got, "5") || !strings.Contains(got, "…") || !strings.Contains(got, "3") {
		t.Fatalf("runs %q, want the text up to 3 and the ellipsis", got)
	}
}

// Content that fits greedily but not once balanced is clamped after the
// balance.
func TestLineClampBalanceCausesClamp(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><style>.c{line-clamp:auto;font-family:monospace;width:9.1ch;line-height:1;max-height:3lh;text-wrap:balance}span{font-size:2em}</style><div class=c>1 2 <span>3</span> <span>4</span> 5 6</div>`)
	got := allText(l)
	if strings.Contains(got, "4") || strings.Contains(got, "5") || !strings.Contains(got, "…") || !strings.Contains(got, "3") {
		t.Fatalf("runs %q, want the text up to 3 and the ellipsis", got)
	}
}

// A clamp container clips floats that hang past its limited block-end
// content edge, on the block axis only.
func TestLineClampClipsFloatsAtContentEdge(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><style>.c{line-clamp:auto;height:100px;padding-bottom:20px}aside{float:left;width:100px;height:200px;background:green}</style><div class=c><aside></aside></div>`)
	var clipped bool
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		if it.Kind == ItemPushClipRect || it.Kind == ItemPushClipRRect || it.Kind == ItemPushClipPath {
			clipped = true
		}
	}
	if !clipped {
		t.Fatal("no clip around the floats")
	}
}
