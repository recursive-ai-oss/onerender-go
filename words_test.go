package onerender

import (
	"strings"
	"testing"
	"unicode/utf16"
)

// segmented writes s with a bar between the segments a double click selects.
func segmented(s string) string {
	u := utf16.Encode([]rune(s))
	bs := wordBounds(s)
	var parts []string
	for i := 0; i+1 < len(bs); i++ {
		parts = append(parts, string(utf16.Decode(u[bs[i]:bs[i+1]])))
	}
	return strings.Join(parts, "|")
}

// The segments Chrome selects on a double click.
func TestWordSegments(t *testing.T) {
	for _, want := range []string{
		"person0|@|example|.|com",
		"a|.|b|.|c| |end|.",
		"foo|.|.|bar| |.|x| |y|.",
		"3.14| |1,000| |1.000,5| |a|.|1| |1|.|a| |x2|.|y",
		"a|:|b| |c|:| |:|d| |1|:|2| |a|;|b| |1;0| |a|,|b| |1|,|a",
		"can't| |don’t| |'|quoted|'| |rock'n'roll| |5'6| |a|'|'|b",
		"snake_case| |__init__| |a_|.|b| |a|.|_b| |_| |x_1|.|y",
		"well|-|known| |e|-|mail",
		"a·b| |a|：|b| |a‧b| |a|．|b| |a﹒b| |a|﹕|b| |a״b| |a·b",
		"http|:|/|/|x|.|io|/|p|?|q|=|1|&|r|#|s| |a|/|b| |(|par|)",
		"two|  |spaces|  |here|   |end",
		"e|.|g|.| |U|.|S|.|A|.| |v1.2.3| |10.5px| |$|5.00| |50|%| |#|tag| |@|me",
		"１２．３| |ａ|．|ｂ| |½| |x|²|.|y",
		"example|.| |Next",
		"a\u00a0|b| |c\u00adb",
		"",
	} {
		s := strings.ReplaceAll(want, "|", "")
		if s == "a\u00a0b c\u00adb" {
			want = "a|\u00a0|b| |c\u00adb"
		}
		if got := segmented(s); got != want {
			t.Errorf("segments of %q:\n got %q\nwant %q", s, got, want)
		}
	}
}

func TestDoubleClickStopsAtFullStop(t *testing.T) {
	const doc = `<body style="margin:0;font:14px Liberation Sans"><div id=d style="width:352px">person0@example.com</div>` +
		`<input id=i style="font:14px Liberation Sans;width:300px" value="person0@example.com">` +
		`<div contenteditable id=h>person0@example.com</div>`
	p := newTestPage(t, doc, 400, 300)
	n := textNodeWith(t, p, "person0")
	r := p.TextRects(n)[0]
	click := func(x, y float64) {
		p.Advance(2000)
		p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y, ClickCount: 2})
		p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y, ClickCount: 2})
	}
	click(r.X+r.W-6, r.Y+r.H/2)
	if got := p.SelectedText(); got != "com" {
		t.Errorf("page text: selected %q", got)
	}
	ir, _ := p.BoundingClientRect(byID(t, p, "i"))
	click(ir.X+12, ir.Y+ir.H/2)
	if st, _ := p.State(byID(t, p, "i")); st.SelectionStart != 0 || st.SelectionEnd != 7 {
		t.Errorf("input: selected %d-%d", st.SelectionStart, st.SelectionEnd)
	}
	hr, _ := p.BoundingClientRect(byID(t, p, "h"))
	click(hr.X+r.W-6, hr.Y+hr.H/2)
	if got := p.SelectedText(); got != "com" {
		t.Errorf("editing host: selected %q", got)
	}
}
