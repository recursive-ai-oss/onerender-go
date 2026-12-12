package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// itemsWithoutCaret returns the items of a list but the caret, which a paint
// puts last and which the page's selection places.
func itemsWithoutCaret(l *DisplayList) []Item {
	n := l.Len()
	if n > 0 && l.Item(n-1).Kind == ItemFillRect && l.Item(n-1).ID&0xffff0000 == MakeItemID(0, partCaret, 0)&0xffff0000 {
		n--
	}
	out := make([]Item, n)
	for i := range out {
		out[i] = *l.Item(i)
		out[i].aux = 0
	}
	return out
}

func equalItemLists(tb testing.TB, a, b []Item) bool {
	tb.Helper()
	if len(a) != len(b) {
		tb.Logf("lengths %d and %d", len(a), len(b))
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			tb.Logf("item %d differs:\n  %+v\n  %+v", i, a[i], b[i])
			return false
		}
	}
	return true
}

// samePayloads compares the glyph runs of two lists with the same items: the
// run data and every glyph with its position.
func samePayloads(tb testing.TB, a, b *DisplayList) bool {
	tb.Helper()
	for i := 0; i < a.Len() && i < b.Len(); i++ {
		if a.Item(i).Kind != ItemGlyphRun || b.Item(i).Kind != ItemGlyphRun {
			continue
		}
		ra, rb := *a.RunOf(i), *b.RunOf(i)
		ga, xa, ya, ca := a.GlyphsOf(i)
		gb, xb, yb, cb := b.GlyphsOf(i)
		if ra.Face != rb.Face || ra.Size != rb.Size || ra.Origin != rb.Origin || ra.Color != rb.Color || ra.Text != rb.Text ||
			fmt.Sprint(ga, xa, ya, ca) != fmt.Sprint(gb, xb, yb, cb) {
			tb.Logf("run %d differs: %q and %q", i, ra.Text, rb.Text)
			return false
		}
	}
	return true
}

// TestTypingPatchEqualsFresh types letters, deletions, line breaks and pasted
// text at random places of an editing host and checks that the list kept by
// patching is the list a full paint of the same page makes, item for item, and that the plain
// letters were patched rather than painted in full.
func TestTypingPatchEqualsFresh(t *testing.T) {
	seeds, steps := 4, 40
	if testing.Short() {
		seeds, steps = 2, 25
	}
	variants := []struct {
		name         string
		pre, post    string
		opts         PaintOptions
		mustPatch    bool
		hostStyle    string
		withBoldSpan bool
	}{
		{"plain", "", "", PaintOptions{}, true, "width:300px", true},
		{"tags", "", "", PaintOptions{Tags: true}, false, "width:300px", true},
		{"scroller", `<div style="overflow:auto;height:900px;width:340px">`, `</div>`, PaintOptions{}, false, "width:300px", true},
		{"pre-wrap", "", "", PaintOptions{}, false, "width:300px;white-space:pre-wrap", false},
		{"transformed", `<div style="transform:translate(10px,5px);opacity:0.9">`, `</div>`, PaintOptions{}, false, "width:300px", true},
	}
	for s := 0; s < seeds; s++ {
		for _, v := range variants {
			t.Run(fmt.Sprintf("%s/seed%d", v.name, s), func(t *testing.T) {
				r := rand.New(rand.NewSource(int64(500 + s)))
				var sb strings.Builder
				for i := 0; i < 120; i++ {
					switch r.Intn(6) {
					case 0:
						fmt.Fprintf(&sb, `<p>paragraph %d with <b>bold words</b> and <i>some italic</i> text that is long enough to wrap onto a second line of the host</p>`, i)
					case 1:
						fmt.Fprintf(&sb, `<p style="text-align:center">centred %d</p>`, i)
					default:
						fmt.Fprintf(&sb, `<p>paragraph %d of plain text</p>`, i)
					}
				}
				p := newTestPage(t, `<meta charset=utf-8><body style="margin:8px;font:16px Liberation Sans">`+v.pre+`<div id=h contenteditable style="`+v.hostStyle+`">`+sb.String()+`</div>`+v.post, 800, 20000)
				h := byID(t, p, "h")
				p.Focus(h, FocusOptions{FromKeyboard: true})
				l := NewDisplayList()
				if err := p.Paint(l, v.opts); err != nil {
					t.Fatal(err)
				}
				patched := 0
				for step := 0; step < steps; step++ {
					paras := []NodeID{}
					for n := p.Tree().FirstChild(h); n != NoNode; n = p.Tree().NextSibling(n) {
						paras = append(paras, n)
					}
					pn := paras[r.Intn(len(paras))]
					tn := p.Tree().FirstChild(pn)
					if tn == NoNode || p.Tree().Kind(tn) != NodeText {
						continue
					}
					at := r.Intn(utf16Len(p.Tree().Text(tn)) + 1)
					p.SetSelection(TextPosition{Node: tn, Offset: at}, TextPosition{Node: tn, Offset: at})
					full := p.fullPaints
					op := r.Intn(8)
					switch op {
					case 0:
						p.KeyDown(KeyInput{Key: "Enter"})
					case 1:
						p.KeyDown(KeyInput{Key: "Backspace"})
					case 2:
						p.InsertText("pasted words that make the line longer and wrap")
					default:
						p.InsertText(string(rune('a' + r.Intn(26))))
					}
					if err := p.Paint(l, v.opts); err != nil {
						t.Fatal(err)
					}
					if p.fullPaints == full {
						patched++
					}
					fl := NewDisplayList()
					if err := p.Paint(fl, v.opts); err != nil {
						t.Fatal(err)
					}
					if !samePayloads(t, l, fl) || !equalItemLists(t, itemsWithoutCaret(l), itemsWithoutCaret(fl)) {
						t.Fatalf("step %d (op %d): patched list differs from a full paint", step, op)
					}
				}
				t.Logf("%d of %d edits patched", patched, steps)
				if v.mustPatch && patched < steps/4 {
					t.Fatalf("only %d of %d edits were patched", patched, steps)
				}
			})
		}
	}
}

// FuzzTypingPatch edits a small editing host from a byte stream and checks
// after every edit that the list kept by patching is the list a full paint
// makes.
func FuzzTypingPatch(f *testing.F) {
	f.Add([]byte{3, 9, 1, 40, 0, 7, 2, 2, 5, 30, 4, 4})
	f.Add([]byte{0, 0, 0, 1, 1, 1, 2, 200, 3, 8, 5})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 120 {
			data = data[:120]
		}
		var sb strings.Builder
		for i := 0; i < 12; i++ {
			if i%3 == 0 {
				fmt.Fprintf(&sb, `<p>item %d with <b>bold</b> and plain text to wrap around the host</p>`, i)
			} else {
				fmt.Fprintf(&sb, `<p>item %d</p>`, i)
			}
		}
		p := newTestPage(t, `<meta charset=utf-8><body style="margin:8px;font:16px Liberation Sans"><div id=h contenteditable style="width:200px">`+sb.String()+`</div>`, 800, 4000)
		h := byID(t, p, "h")
		p.Focus(h, FocusOptions{FromKeyboard: true})
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i+2 < len(data); i += 3 {
			var paras []NodeID
			for n := p.Tree().FirstChild(h); n != NoNode; n = p.Tree().NextSibling(n) {
				paras = append(paras, n)
			}
			tn := p.Tree().FirstChild(paras[int(data[i])%len(paras)])
			if tn == NoNode || p.Tree().Kind(tn) != NodeText {
				continue
			}
			at := int(data[i+1]) % (utf16Len(p.Tree().Text(tn)) + 1)
			p.SetSelection(TextPosition{Node: tn, Offset: at}, TextPosition{Node: tn, Offset: at})
			switch data[i+2] % 6 {
			case 0:
				p.KeyDown(KeyInput{Key: "Enter"})
			case 1:
				p.KeyDown(KeyInput{Key: "Backspace"})
			case 2:
				p.InsertText("some pasted words")
			default:
				p.InsertText(string(rune('a' + data[i+2]%26)))
			}
			if err := p.Paint(l, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
			fl := NewDisplayList()
			if err := p.Paint(fl, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
			if !samePayloads(t, l, fl) || !equalItemLists(t, itemsWithoutCaret(l), itemsWithoutCaret(fl)) {
				t.Fatalf("edit %d: patched list differs from a full paint", i/3)
			}
		}
	})
}
