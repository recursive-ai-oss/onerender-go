package onerender

import (
	"strings"
	"testing"
)

const frameTestPage = `<body style="margin:0"><div style="width:50px;height:20px;background:#c00"></div>` +
	`<iframe style="display:block;border:0;width:120px;height:80px" srcdoc="<body style='margin:0'><div style='width:50px;height:20px;background:#00c'>hi</div><p>text</p>"></iframe>` +
	`<iframe style="display:block;border:0;width:60px;height:40px" srcdoc="<body style='margin:0'><div style='width:50px;height:20px;background:#0c0'></div>"></iframe>`

func TestFrameItemsAreSaltedAndBalanced(t *testing.T) {
	p := newTestPage(t, frameTestPage, 300, 300)
	l := paintList(t, p) // Validate: no duplicate id, every scope closed
	if !l.frames {
		t.Fatal("the list does not say it holds nested documents")
	}
	var inFrame, glyphs int
	seen := map[ItemID]bool{}
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		if it.ID == 0 {
			continue // a pop
		}
		if seen[it.ID] {
			t.Fatalf("id %#x appears twice", uint64(it.ID))
		}
		seen[it.ID] = true
		if it.Kind == ItemGlyphRun {
			glyphs++
		}
		if it.Node != NoNode && p.tree.nodes[it.Node].tag == "iframe" {
			inFrame++
		}
	}
	if inFrame < 6 || glyphs < 2 {
		t.Errorf("nested items missing: %d items for the frames, %d glyph runs", inFrame, glyphs)
	}
	// The same page paints the same list again.
	l2 := paintList(t, newTestPage(t, frameTestPage, 300, 300))
	if !listsClose(t, l, l2) {
		t.Error("two paints of the same page differ")
	}
}

func TestPatchAnimationsRepaintsWhileFramesAreInTheList(t *testing.T) {
	src := `<style>@keyframes s{from{transform:translateX(0)}to{transform:translateX(100px)}}div.m{animation:s 1s linear forwards;width:10px;height:10px;background:#c00}</style><div class=m></div>`
	p := newTestPage(t, src, 300, 300)
	l := paintList(t, p)
	p.SetTime(200)
	if p.PatchAnimations(l, nil) {
		t.Fatal("without a frame the animation patches the list")
	}
	src = strings.Replace(src, `<div class=m></div>`, `<div class=m></div><iframe srcdoc="x" style="width:20px;height:20px"></iframe>`, 1)
	p = newTestPage(t, src, 300, 300)
	l = paintList(t, p)
	p.SetTime(200)
	if !p.PatchAnimations(l, nil) {
		t.Fatal("a list with a nested document must be painted afresh, not patched")
	}
}

func TestFrameLimits(t *testing.T) {
	// A page that embeds itself stops at the depth limit.
	calls := 0
	p := NewPage(Options{Width: 200, Height: 200, Fonts: loadTestFonts(t), BaseURL: "https://x.test/",
		Documents: func(string) (string, bool) {
			calls++
			return `<body style="margin:0"><iframe src="self.html" style="display:block;border:0;width:150px;height:150px"></iframe>`, true
		}})
	if err := p.LoadDocument(parseHTML(t, `<iframe src="self.html" style="display:block;border:0;width:180px;height:180px"></iframe>`)); err != nil {
		t.Fatal(err)
	}
	l := paintList(t, p)
	if calls != 5 {
		t.Errorf("resolver asked %d times, want 5 (the page and four nested levels)", calls)
	}
	if l.Len() > 100 {
		t.Errorf("%d items for a chain of empty frames", l.Len())
	}
	// More frames than a page may hold: the rest show nothing.
	var b strings.Builder
	for i := 0; i < 1000; i++ {
		b.WriteString(`<iframe srcdoc="<p>x" style="width:3px;height:3px;border:0"></iframe>`)
	}
	p = newTestPage(t, b.String(), 300, 300)
	paintList(t, p)
	if n := len(p.freg.pages); n != maxPageFrames {
		t.Errorf("%d nested pages made, want the limit %d", n, maxPageFrames)
	}
}
