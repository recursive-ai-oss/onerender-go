package onerender

import (
	"fmt"
	"testing"
)

func TestSpellingErrorColourAndShadowApplyToMarkedGlyphs(t *testing.T) {
	const doc = `<style>div::spelling-error{color:#ff0000;text-shadow:3px 2px #0000ff}</style><body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable>teh cat</div>`
	p := newTestPage(t, doc, 400, 200)
	newDictHost(p, "the cat")
	focusHost(t, p, "h")
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	red, blue, black := 0, 0, 0
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind != ItemGlyphRun {
			continue
		}
		switch l.RunOf(i).Color {
		case Color{R: 1, A: 1}:
			red++
		case Color{B: 1, A: 1}:
			blue++
		case Color{A: 1}:
			black++
		}
	}
	if red == 0 || blue == 0 || black == 0 {
		t.Fatalf("glyph runs: red %d, shadow blue %d, other text black %d; want all present", red, blue, black)
	}
}

func TestSpellingErrorThicknessReachesDecoration(t *testing.T) {
	paint := func(th string) float64 {
		doc := `<style>div::spelling-error{text-decoration:underline red ` + th + `}</style><body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable>teh cat</div>`
		p := newTestPage(t, doc, 400, 200)
		newDictHost(p, "the cat")
		focusHost(t, p, "h")
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		var h float64
		for i := 0; i < l.Len(); i++ {
			if it := l.Item(i); it.ID.Part() == partDeco+1 && it.Rect.W > 0 {
				h = it.Rect.H
			}
		}
		return h
	}
	if a, b := paint("1px"), paint("4px"); a == 0 || b <= a {
		t.Fatalf("decoration height with 1px %v and 4px %v: thickness not applied", a, b)
	}
}

func TestWheelHostConsumedFiresEventScrollsNothing(t *testing.T) {
	p := newTestPage(t, scrollDoc, 400, 300)
	box := byID(t, p, "box")
	var got float64
	p.AddEventListener(box, "wheel", func(e *Event) { got = e.DeltaY }, ListenerOptions{})
	p.Wheel(WheelInput{X: 50, Y: 50, DY: 40, HostConsumed: true})
	if got != 40 {
		t.Errorf("wheel listener saw DeltaY %v, want 40", got)
	}
	if x, y := p.ScrollOffset(box); x != 0 || y != 0 {
		t.Errorf("scroller moved to %v,%v", x, y)
	}
	if _, y := p.ScrollOffset(p.Tree().Root()); y != 0 {
		t.Errorf("viewport moved to %v", y)
	}
	p.Wheel(WheelInput{X: 50, Y: 50, DY: 40})
	if _, y := p.ScrollOffset(box); y != 40 {
		t.Errorf("an ordinary wheel scrolled %v, want 40", y)
	}
}

func TestInputColorFiresInputOnly(t *testing.T) {
	p := newTestPage(t, `<body><input id=c type=color value="#112233">`, 400, 200)
	c := byID(t, p, "c")
	var in, ch int
	p.AddEventListener(c, "input", func(*Event) { in++ }, ListenerOptions{})
	p.AddEventListener(c, "change", func(*Event) { ch++ }, ListenerOptions{})
	p.InputColor(c, "#ABCDEF")
	p.InputColor(c, "#abcdef") // unchanged
	if in != 1 || ch != 0 || ctlValue(p, c) != "#abcdef" {
		t.Fatalf("after InputColor: input %d change %d value %q", in, ch, ctlValue(p, c))
	}
	p.ChooseColor(c, "#fedcba")
	if in != 2 || ch != 1 {
		t.Fatalf("after ChooseColor: input %d change %d", in, ch)
	}
}

// glyphColours paints the page and lists the colour of every glyph run.
func glyphColours(t *testing.T, p *Page) []Color {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var out []Color
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind == ItemGlyphRun {
			out = append(out, l.RunOf(i).Color)
		}
	}
	return out
}

// In forced colors mode a link is LinkText, or VisitedText once visited, even
// when an author rule hands it the colour of its parent.
func TestForcedColorsLinkIgnoresInheritedAuthorColour(t *testing.T) {
	const body = `<body style="margin:0;color:#c00"><p><a href="/seen">seen</a> <a href="/unseen">unseen</a></p>`
	paint := func(rule string) []Color {
		p := newTestPage(t, rule+body, 300, 100)
		p.SetMedia(MediaFeatures{ForcedColors: true})
		p.SetVisitedURLs([]string{"/seen"})
		p.Layout()
		return glyphColours(t, p)
	}
	want := paint("")
	got := paint("<style>a{color:inherit}</style>")
	if len(want) != len(got) || len(want) < 2 {
		t.Fatalf("runs: %d vs %d", len(want), len(got))
	}
	for i := range want {
		if want[i] != got[i] {
			t.Errorf("run %d: %v with a{color:inherit}, %v without", i, got[i], want[i])
		}
	}
}

// text-emphasis-color of a visited link follows the visited cascade.
func TestVisitedTextEmphasisColour(t *testing.T) {
	const doc = `<style>a{color:#00f;text-emphasis:filled circle #0a0}a:visited{text-emphasis-color:#f0f}</style><body style="margin:0"><a href="/seen">ab</a> <a href="/unseen">cd</a>`
	p := newTestPage(t, doc, 300, 100)
	p.SetVisitedURLs([]string{"/seen"})
	p.Layout()
	cols := glyphColours(t, p)
	var magenta, green int
	for _, c := range cols {
		switch c {
		case Color{R: 1, B: 1, A: 1}:
			magenta++
		case Color{G: 0xaa / 255.0, A: 1}:
			green++
		}
	}
	if magenta == 0 || green == 0 {
		t.Errorf("emphasis marks: visited magenta %d, unvisited green %d (runs %v)", magenta, green, cols)
	}
}

// An unpaired surrogate (a character reference, or bytes that are not UTF-8)
// right after a segment break is a character of its own: it sits on the line
// that break starts and the lines keep their height.
func TestInvalidCharacterAfterSegmentBreakIsOwnCharacter(t *testing.T) {
	for _, tail := range []string{"&#xD800;b", "\xed\xa0\x80b", "\xffb", "&#xDC00;"} {
		p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><div id=d style="white-space:pre-line;width:200px">a
`+tail+`</div>`, 300, 200)
		r := firstRect(p, byID(t, p, "d"))
		one := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><div id=d>a</div>`, 300, 200)
		h := firstRect(one, byID(t, one, "d")).H
		if r.H != 2*h {
			t.Errorf("%q: height %v, want two lines of %v", tail, r.H, h)
		}
	}
}

// A video's speed list is not cut to the element: it rises above it as far as
// the top of the page, and its rows take the pointer there.
func TestVideoSpeedListRisesAboveTheElement(t *testing.T) {
	h := &fakeMedia{rate: true}
	p, id := mediaElPage(t, `<div style="height:400px"></div><video id=m src=a.mp4 controls style="display:block;width:700px;height:120px"></video>`, h)
	m := p.MediaElement(id)
	sk := h.players[0].req.Sink
	sk.MetadataLoaded(100, 700, 120)
	sk.ReadyStateChanged(MediaHaveEnoughData)
	click(p, 700-24, 400+120-48) // the overflow button
	panel, _, _, _ := p.menuGeo(m)
	click(p, panel.X+10, panel.Y+10) // Playback speed
	if m.ui.menu != 2 {
		t.Fatal("speed list closed")
	}
	panel, rows, first, _ := p.menuGeo(m)
	if rows != len(m.menuRows()) || first != 0 {
		t.Fatalf("%d of %d rows show from %d, want them all", rows, len(m.menuRows()), first)
	}
	if panel.Y >= 400 || panel.Y < 0 {
		t.Fatalf("panel at y=%v: want it above the element (400) and inside the page", panel.Y)
	}
	click(p, panel.X+10, panel.Y+float64(rows-1)*mediaMenuRowH+mediaMenuRowH/2) // the last row, 2
	if m.PlaybackRate() != 2 || m.ui.menu != 0 {
		t.Fatalf("rate %v menu %v", m.PlaybackRate(), m.ui.menu)
	}
}

// A colour set while the picker is open paints as a page loaded with that
// colour.
func TestInputColorPaintsAsFreshPage(t *testing.T) {
	const doc = `<body style="margin:0"><input id=c type=color value="%s">`
	p := newTestPage(t, fmt.Sprintf(doc, "#112233"), 200, 80)
	p.InputColor(byID(t, p, "c"), "#ff8800")
	a, b := NewDisplayList(), NewDisplayList()
	if err := p.Paint(a, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := newTestPage(t, fmt.Sprintf(doc, "#ff8800"), 200, 80).Paint(b, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if !listsEqual(t, a, b) {
		t.Fatal("the list after InputColor differs from a fresh page's")
	}
}
