package onerender

import "testing"

const tcyPage = `<body style="margin:0"><p style="writing-mode:vertical-rl;margin:0;font:20px/20px Liberation Sans">ab<span id=s style="text-combine-upright:%s">%s</span>cd</p></body>`

func tcyPageOf(t *testing.T, value, text string) *Page {
	t.Helper()
	src := tcyPage
	for _, r := range [][2]string{{"%s", value}, {"%s", text}} {
		for i := 0; i+2 <= len(src); i++ {
			if src[i:i+2] == r[0] {
				src = src[:i] + r[1] + src[i+2:]
				break
			}
		}
	}
	return newTestPage(t, src, 400, 300)
}

// A text-combine-upright cell takes the room of one upright character, one em
// along the line, whatever its text (CSS Writing Modes 4 section 9.1.2).
func TestTextCombineAllIsOneEm(t *testing.T) {
	for _, text := range []string{"2024", "7", "AB"} {
		p := tcyPageOf(t, "all", text)
		if r := rectOf(t, p, "s"); !near(r.H, 20) {
			t.Errorf("%q: cell is %v along the line, want 20", text, r)
		}
	}
	p := tcyPageOf(t, "none", "2024")
	if r := rectOf(t, p, "s"); r.H < 30 {
		t.Errorf("uncombined text is %v along the line, want more than one em", r)
	}
}

// With digits, only runs of at most the given number of digits combine.
func TestTextCombineDigits(t *testing.T) {
	p := tcyPageOf(t, "digits 2", "12")
	if r := rectOf(t, p, "s"); !near(r.H, 20) {
		t.Errorf("two digits: %v, want one em", r)
	}
	p = tcyPageOf(t, "digits 2", "123")
	if r := rectOf(t, p, "s"); r.H < 30 {
		t.Errorf("three digits with a limit of two combined: %v", r)
	}
	p = tcyPageOf(t, "digits 4", "1234")
	if r := rectOf(t, p, "s"); !near(r.H, 20) {
		t.Errorf("four digits with a limit of four: %v, want one em", r)
	}
}

// The property has no effect in a horizontal line.
func TestTextCombineHorizontalIgnored(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><p style="margin:0;font:20px/20px Liberation Sans"><span id=s style="text-combine-upright:all">2024</span></p></body>`, 400, 300)
	if r := rectOf(t, p, "s"); r.W < 30 {
		t.Errorf("horizontal text combined: %v", r)
	}
}

// A sequence that a box boundary only interrupts does not combine (section
// 9.1.1), but the same digits next to ordinary text do.
func TestTextCombineAcrossBoxBoundary(t *testing.T) {
	src := `<body style="margin:0"><p style="writing-mode:vertical-rl;margin:0;font:20px/20px Liberation Sans;text-combine-upright:digits 4">x<span id=a>12</span><span id=b>34</span></p></body>`
	p := newTestPage(t, src, 400, 300)
	if r := rectOf(t, p, "a"); r.H < 20.5 {
		t.Errorf("12 next to 34 combined: %v", r)
	}
	src = `<body style="margin:0"><p style="writing-mode:vertical-rl;margin:0;font:20px/20px Liberation Sans">x<span id=a style="text-combine-upright:digits 4">12</span>y</p></body>`
	p = newTestPage(t, src, 400, 300)
	if r := rectOf(t, p, "a"); !near(r.H, 20) {
		t.Errorf("12 between ordinary text: %v, want one em", r)
	}
}

// Glyphs wider than the cell are drawn compressed to it.
func TestTextCombineCompressesGlyphs(t *testing.T) {
	p := tcyPageOf(t, "all", "2024")
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	span := p.Tree().FirstChild(byID(t, p, "s"))
	found := false
	for i, it := range l.All() {
		if it.Kind != ItemGlyphRun || it.Node != span {
			continue
		}
		found = true
		if it.Root.W > 20.5 || it.Root.W < 19.5 {
			t.Errorf("item %d: glyphs cover %v, want one em across", i, it.Root)
		}
	}
	if !found {
		t.Fatal("no glyph run for the combined text")
	}
}
