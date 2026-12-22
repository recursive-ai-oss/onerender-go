package onerender

import "testing"

func TestWordAcrossInlineElements(t *testing.T) {
	const head = `<body style="margin:20px;font:16px/20px Liberation Sans;width:300px">`
	for _, c := range []struct {
		name, body, at string
		right          bool
		want           string
	}{
		{"from the first part", `<div>bold.te<b>xt</b> more</div>`, "bold.te", false, "text"},
		{"from the second part", `<div>bold.te<b>xt</b> more</div>`, "xt", false, "text"},
		{"right of the line", `<div>bold te<b>xt</b></div>`, "xt", true, "text"},
		{"host", `<div contenteditable>bold te<b>xt</b> more</div>`, "xt", false, "text"},
		{"host, right of the line", `<div contenteditable>bold te<b>xt</b></div>`, "xt", true, "text"},
		{"not across br", `<div>one<br>two</div>`, "two", false, "two"},
		{"not across an image", `<div>one<img width=4 height=4>two</div>`, "two", false, "two"},
		{"inside an inline block", `<div>a<span style="display:inline-block">in<i>ner</i></span>b</div>`, "ner", false, "inner"},
		{"newline in the next node", "<div style='white-space:pre'><span>foo</span>\nbar</div>", "foo", true, "\n"},
	} {
		p := newTestPage(t, head+c.body, 400, 300)
		r := p.TextRects(textNodeWith(t, p, c.at))[0]
		x := r.X + 3
		if c.at == "bold.te" {
			x = r.X + r.W - 6
		}
		if c.right {
			x = 315
		}
		doubleClickAt(p, x, r.Y+r.H/2)
		if got := p.SelectedText(); got != c.want {
			t.Errorf("%s: selected %q, want %q", c.name, got, c.want)
		}
	}
}

func TestHostWordKeysAcrossInlineElements(t *testing.T) {
	const doc = `<div contenteditable id=h>one te<b>xt</b> end</div>`
	p := newTestPage(t, doc, 400, 300)
	focusHost(t, p, "h")
	one := textNodeWith(t, p, "one")
	p.SetSelection(TextPosition{one, 4}, TextPosition{one, 4})
	keys(p, "C-ArrowRight")
	if _, f, _ := p.Selection(); f != (TextPosition{textNodeWith(t, p, "xt"), 2}) {
		t.Errorf("right: caret at %v", f)
	}
	keys(p, "C-ArrowLeft")
	if _, f, _ := p.Selection(); f != (TextPosition{one, 4}) {
		t.Errorf("left: caret at %v", f)
	}
	keys(p, "C-Delete")
	if got := p.DOMNode(byID(t, p, "h")).TextContent(); got != "one \u00a0end" && got != "one  end" {
		t.Errorf("delete: %q", got)
	}
}
