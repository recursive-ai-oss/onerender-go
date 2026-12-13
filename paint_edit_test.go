package onerender

import (
	"fmt"
	"strings"
	"testing"
)

func editRows(n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "<p>row %d with a few words</p>", i)
	}
	return sb.String()
}

// A block laid out alone gives the retained list the items a fresh paint makes:
// its own are painted again where they stand and the blocks it moved are
// shifted, for a control painted as a unit and for a plain editing host.
func TestLayoutAloneEditPatchesList(t *testing.T) {
	rows := editRows
	cases := []struct {
		name, html string
		keys       []string
		want       int // least number of keys patched
	}{
		{"textarea", `<!doctype html><body style="margin:0">` + rows(3) + `<textarea id=t style="width:300px;height:100px"></textarea><input style="width:100px">` + rows(60), []string{"a", "Enter", "b", "Enter", "c", "d", "Backspace", "Enter", "Enter", "e", "Backspace", "Backspace"}, 10},
		{"input", `<!doctype html><body style="margin:0">` + rows(3) + `<input id=t style="width:100px">` + rows(60), []string{"a", "b", "c", "Backspace", "d"}, 5},
		{"host", `<!doctype html><body style="margin:0">` + rows(3) + `<div id=t contenteditable style="width:300px"></div>` + rows(30), []string{"a", "Enter", "b", "Backspace", "c", "Enter", "Enter", "d", "Backspace", "Backspace", "Backspace"}, 9},
		{"host margins", `<!doctype html><body style="margin:0">` + rows(3) + `<div id=t contenteditable style="width:300px;margin:9px 0;background:#eef;border:1px solid"></div>` + rows(30), []string{"a", "Enter", "b", "Backspace", "c", "Enter", "Backspace", "Backspace"}, 7},
		{"host in a scroller", `<!doctype html><body style="margin:0">` + rows(3) + `<div style="height:200px;width:400px;overflow:auto"><div id=t contenteditable style="width:300px"></div>` + rows(30) + `</div>` + rows(10), []string{"a", "Enter", "b", "Enter", "Enter", "c", "Backspace", "Backspace", "Enter", "d", "Backspace"}, 9},
		// a line that makes the box scroll, or stop scrolling, is a full layout
		{"host at the end of a scroller", `<!doctype html><body style="margin:0">` + rows(3) + `<div style="height:120px;width:400px;overflow:auto">` + rows(3) + `<div id=t contenteditable style="width:300px">x</div></div>` + rows(10), []string{"a", "Enter", "b", "Enter", "Enter", "c", "Backspace", "Backspace", "Enter", "d", "Backspace"}, 5},
		{"nested host", `<!doctype html><body style="margin:0">` + rows(3) + `<div style="padding:3px;border:1px solid"><div id=t contenteditable style="width:300px"><p>one</p><p>two</p></div><p>after</p></div>` + rows(30), []string{"a", "Enter", "b", "Backspace", "Enter", "Enter", "Backspace", "Backspace"}, 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := newTestPage(t, c.html, 600, 400)
			h := byID(t, p, "t")
			p.Focus(h, FocusOptions{FromKeyboard: true})
			p.Layout()
			kept := NewDisplayList()
			if err := p.Paint(kept, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
			patched := 0
			for i, key := range c.keys {
				p.KeyDown(KeyInput{Key: key})
				p.Layout()
				if patchedPaint(t, p, kept) {
					patched++
				} else {
					t.Logf("step %d (%q): painted in full", i, key)
				}
				samePaint(t, p, kept, fmt.Sprintf("step %d (%q)", i, key))
			}
			if patched < c.want {
				t.Errorf("%d of %d edits patched into the list, want at least %d", patched, len(c.keys), c.want)
			}
		})
	}
}
