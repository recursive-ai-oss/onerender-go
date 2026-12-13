package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// outerPage builds a page with rows of blocks around the boxes the outer-size
// tests change: t holds text, w has a width that is changed.
func outerPage(tb testing.TB, shape int, rows int) (*Page, NodeID, NodeID) {
	tb.Helper()
	var sb strings.Builder
	// Shapes from 4 on are those below in quirks mode (no doctype), where
	// html and body fill the viewport.
	if shape >= 4 {
		shape -= 4
	} else {
		sb.WriteString(`<!doctype html>`)
	}
	sb.WriteString(`<body style="margin:0">`)
	row := func(i int) {
		fmt.Fprintf(&sb, "<p>row %d with some words to wrap around</p>", i)
	}
	for i := 0; i < rows; i++ {
		row(i)
	}
	switch shape {
	case 0: // plain nesting, margins collapse through the wrappers
		sb.WriteString(`<div><div><p id=t>text</p></div></div><div id=w style="width:100px;background:red"><p>box with a width that wraps its text</p></div>`)
	case 1: // padding and borders stop the collapse; the changed box is last
		sb.WriteString(`<div style="padding:3px;border:1px solid"><p id=t>text</p><div id=w style="width:100px;margin:5px 0"><p>box with a width that wraps its text</p></div></div>`)
	case 2: // an editing host that is empty at first
		sb.WriteString(`<div id=t contenteditable style="width:300px;margin:7px 0"></div><div id=w style="width:100px;height:40px"><p>fixed height box</p></div>`)
	case 3: // a wrapper of a given height
		sb.WriteString(`<div style="height:300px"><p id=t>text</p><div id=w style="width:100px;margin:9px 0 4px"><p>box with a width that wraps its text</p></div></div>`)
	}
	for i := rows; i < 2*rows; i++ {
		row(i)
	}
	p := newTestPage(tb, sb.String(), 600, 400)
	return p, byID(tb, p, "t"), byID(tb, p, "w")
}

// An edit that changes the size of the block it is in gives the page a layout
// that equals the layout of a fresh page with the same edits, in geometry and
// hit results, and is not laid out with the whole page.
func TestOuterSizeRelayoutEqualsFresh(t *testing.T) {
	texts := []string{"text", "a much longer text that wraps over several lines inside the box of the page and so on and on", "x", "line\nbreak", "", "z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z z"}
	for shape := 0; shape < 8; shape++ {
		for _, rows := range []int{40, 2} {
			for seed := int64(1); seed <= 3; seed++ {
				rnd := rand.New(rand.NewSource(seed))
				p, txt, w := outerPage(t, shape, rows)
				type edit struct {
					text  bool
					value string
					width float64
				}
				var edits []edit
				used := 0
				for step := 0; step < 14; step++ {
					var e edit
					if rnd.Intn(3) == 0 {
						e = edit{width: float64(40 + rnd.Intn(400))}
					} else {
						e = edit{text: true, value: texts[rnd.Intn(len(texts))]}
					}
					edits = append(edits, e)
					apply := func(p *Page, txt, w NodeID) {
						tr := p.Tree()
						if e.text {
							target := txt
							if tr.Kind(txt) == NodeElement && tr.FirstChild(txt) != NoNode {
								target = tr.FirstChild(txt)
							}
							if tr.Kind(target) == NodeText {
								tr.SetText(target, e.value)
							} else {
								tr.AppendChild(target, tr.NewText(e.value))
							}
							return
						}
						st := *tr.Style(w)
						st.Width = PxLength(e.width)
						tr.SetStyle(w, &st)
					}
					if shape%4 == 2 && e.text {
						// the host's text node comes and goes
						tr := p.Tree()
						if c := tr.FirstChild(txt); c != NoNode {
							tr.SetText(c, e.value)
						} else {
							tr.AppendChild(txt, tr.NewText(e.value))
						}
					} else {
						apply(p, txt, w)
					}
					p.Layout()
					used += p.contained
					p.contained = 0
					fresh, ft, fw := outerPage(t, shape, rows)
					for _, pe := range edits {
						e := pe
						tr := fresh.Tree()
						if e.text {
							if shape%4 == 2 {
								if c := tr.FirstChild(ft); c != NoNode {
									tr.SetText(c, e.value)
								} else {
									tr.AppendChild(ft, tr.NewText(e.value))
								}
							} else {
								tr.SetText(tr.FirstChild(ft), e.value)
							}
						} else {
							st := *tr.Style(fw)
							st.Width = PxLength(e.width)
							tr.SetStyle(fw, &st)
						}
					}
					fresh.Layout()
					if a, b := dumpGeometry(p), dumpGeometry(fresh); a != b {
						t.Fatalf("shape %d seed %d step %d: incremental layout differs from a fresh one\n%s", shape, seed, step, firstDiff(a, b))
					}
					if a, b := hitSignature(p, 600, 400), hitSignature(fresh, 600, 400); a != b {
						t.Fatalf("shape %d seed %d step %d: hit results differ\n%s", shape, seed, step, firstDiff(a, b))
					}
				}
				// A page of a few rows is shorter than the viewport, where a
				// quirks-mode body stands at its fill and some edits lay out whole.
				if used == 0 && rows >= 40 {
					t.Errorf("shape %d seed %d: no edit was laid out as a block alone", shape, seed)
				}
			}
		}
	}
}

// The first character typed into an empty block-level editing host gives it
// a line, and the blocks after it move down by what the margins around it let
// through, as a layout of the whole page puts them. (A box whose margins
// collapse through it is still laid out with the page.)
func TestFirstCharacterIntoEmptyBlockField(t *testing.T) {
	for _, margin := range []string{"0", "7px 0", "30px 0"} {
		page := func(content string) string {
			var sb strings.Builder
			sb.WriteString(`<!doctype html><body style="margin:0">`)
			sb.WriteString(`<p>first</p><div id=t contenteditable style="width:300px;margin:` + margin + `">` + content + `</div>`)
			for i := 0; i < 60; i++ {
				fmt.Fprintf(&sb, "<p>row %d</p>", i)
			}
			return sb.String()
		}
		p := newTestPage(t, page(""), 600, 400)
		h := byID(t, p, "t")
		p.Focus(h, FocusOptions{FromKeyboard: true})
		p.Layout()
		p.contained = 0
		p.KeyDown(KeyInput{Key: "x"})
		p.Layout()
		if got := p.Tree().FirstChild(h); got == NoNode || p.Tree().Text(got) != "x" {
			t.Fatalf("margin %s: the character was not typed", margin)
		}
		fresh := newTestPage(t, page("x"), 600, 400)
		if a, b := dumpGeometry(p), dumpGeometry(fresh); a != b {
			t.Fatalf("margin %s: differs from a fresh layout\n%s", margin, firstDiff(a, b))
		}
	}
}

// A text area of a given size that gets another line, or its first
// character, is laid out on its own: the page stands as a layout of the whole
// page makes it, and the area was not laid out with the page.
func TestControlEditEqualsFresh(t *testing.T) {
	page := func(value string) string {
		var sb strings.Builder
		sb.WriteString(`<!doctype html><body style="margin:0">`)
		for i := 0; i < 40; i++ {
			fmt.Fprintf(&sb, "<p>row %d</p>", i)
		}
		sb.WriteString(`<textarea id=t style="width:300px;height:100px">` + value + `</textarea><input id=f style="width:150px">`)
		for i := 40; i < 80; i++ {
			fmt.Fprintf(&sb, "<p>row %d</p>", i)
		}
		return sb.String()
	}
	p := newTestPage(t, page(""), 600, 400)
	h := byID(t, p, "t")
	p.Focus(h, FocusOptions{FromKeyboard: true})
	p.Layout()
	typed := ""
	used := 0
	full0 := p.ctlFull
	for i, key := range []string{"a", "Enter", "b", "Enter", "c", "d", "Backspace", "Enter", "Enter", "e", "f", "g", "Backspace", "Backspace"} {
		p.contained = 0
		p.KeyDown(KeyInput{Key: key})
		p.Layout()
		used += p.contained
		switch key {
		case "Enter":
			typed += "\n"
		case "Backspace":
			typed = typed[:len(typed)-1]
		default:
			typed += key
		}
		fresh := newTestPage(t, page(typed), 600, 400)
		fh := byID(t, fresh, "t")
		fresh.Focus(fh, FocusOptions{FromKeyboard: true})
		fresh.SetSelectionRange(fh, len(typed), len(typed), false)
		fresh.Layout()
		a, b := dumpGeometry(p), dumpGeometry(fresh)
		if a != b {
			t.Fatalf("step %d (%q): differs from a fresh layout\n%s", i, key, firstDiff(a, b))
		}
		if a, b := hitSignature(p, 600, 400), hitSignature(fresh, 600, 400); a != b {
			t.Fatalf("step %d (%q): hit results differ from a fresh page\n%s", i, key, firstDiff(a, b))
		}
		if a, b := dumpList(p), dumpList(fresh); a != b {
			t.Fatalf("step %d (%q): display list differs from a fresh page\n%s", i, key, firstDiff(a, b))
		}
	}
	if used == 0 {
		t.Errorf("no edit of the text area was laid out on its own")
	}
	// Typing refreshes the control that was typed into, not every control
	// and all the generated content of the page.
	if n := p.ctlFull - full0; n != 0 {
		t.Errorf("%d passes refreshed every control while typing into one", n)
	}
}

// A text change inside the anonymous block that holds inline content between
// blocks (CSS 2.2 section 9.2.1.1) is laid out in that block alone, and the
// page comes out as a fresh layout of the edited document.
func TestAnonymousBlockTextEditEqualsFresh(t *testing.T) {
	page := func(label string) string {
		var sb strings.Builder
		sb.WriteString(`<!doctype html><body style="margin:0;font:16px/20px 'Liberation Sans'"><div style="width:300px">`)
		sb.WriteString(`<p>first</p><span id=l>` + label + `</span> and <b>bold</b> words<p>middle</p>more <i>loose</i> text`)
		for i := 0; i < 60; i++ {
			fmt.Fprintf(&sb, "<p>row %d</p>", i)
		}
		sb.WriteString(`</div>`)
		return sb.String()
	}
	texts := []string{"label", "a much longer label that wraps over several lines of the narrow box and goes on and on", "x", "z", "two words"}
	p := newTestPage(t, page("label"), 600, 400)
	used := 0
	for i, label := range []int{1, 0, 2, 3, 1, 4, 0, 2} {
		l := byID(t, p, "l")
		tr := p.Tree()
		if c := tr.FirstChild(l); c != NoNode {
			tr.SetText(c, texts[label])
		} else {
			tr.AppendChild(l, tr.NewText(texts[label]))
		}
		p.contained = 0
		p.Layout()
		used += p.contained
		if p.work != 1 {
			t.Errorf("step %d: %d blocks laid out, want the anonymous block alone", i, p.work)
		}
		fresh := newTestPage(t, page(texts[label]), 600, 400)
		if a, b := dumpGeometry(p), dumpGeometry(fresh); a != b {
			t.Fatalf("step %d: differs from a fresh layout\n%s", i, firstDiff(a, b))
		}
		if a, b := hitSignature(p, 600, 400), hitSignature(fresh, 600, 400); a != b {
			t.Fatalf("step %d: hit results differ\n%s", i, firstDiff(a, b))
		}
	}
	if used == 0 {
		t.Error("no edit was laid out in its anonymous block alone")
	}
}
