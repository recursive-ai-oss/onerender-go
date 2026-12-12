package accessibility_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/accessibility"
)

// After many reshapes of a text area (lines gained and lost, its first
// character), the facts of the page equal the facts of a fresh page holding
// the same text.
func TestTextAreaReshapeFactsEqualFresh(t *testing.T) {
	page := func(value string) string {
		var sb strings.Builder
		sb.WriteString(`<body style="margin:0">`)
		for i := 0; i < 30; i++ {
			fmt.Fprintf(&sb, "<p>row %d</p>", i)
		}
		sb.WriteString(`<textarea id=t style="width:200px;height:80px">` + value + `</textarea>`)
		for i := 30; i < 50; i++ {
			fmt.Fprintf(&sb, "<p>row %d</p>", i)
		}
		return sb.String()
	}
	load := func(v string) *onerender.Page {
		doc, err := onehtml.ParseBytes([]byte(page(v)))
		if err != nil {
			t.Fatal(err)
		}
		p := onerender.NewPage(onerender.Options{Width: 600, Height: 400, Fonts: testFonts(t)})
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		return p
	}
	ids := regexp.MustCompile(`\b(ID|Parent|SelectionAnchorNode):\d+ ?`)
	dump := func(p *onerender.Page, kept *onerender.DisplayList) string {
		var f *accessibility.Facts
		var err error
		if kept != nil {
			// the list the page keeps patching, not one painted afresh
			if err = p.Paint(kept, onerender.PaintOptions{}); err == nil {
				f, err = accessibility.FromLayout(p, kept, accessibility.Options{})
			}
		} else {
			f, err = accessibility.FromPage(p, accessibility.Options{})
		}
		if err != nil {
			t.Fatal(err)
		}
		// node ids differ between a typed page and a fresh one
		return ids.ReplaceAllString(fmt.Sprintf("%+v", f.Nodes), "")
	}
	p := load("")
	h := byIDNode(t, p, "t")
	p.Focus(h, onerender.FocusOptions{FromKeyboard: true})
	typed := ""
	kept := onerender.NewDisplayList()
	for i, key := range []string{"a", "Enter", "b", "Enter", "c", "Backspace", "Enter", "Enter", "e", "Backspace", "Backspace", "Backspace"} {
		p.KeyDown(onerender.KeyInput{Key: key})
		switch key {
		case "Enter":
			typed += "\n"
		case "Backspace":
			typed = typed[:len(typed)-1]
		default:
			typed += key
		}
		fresh := load(typed)
		fh := byIDNode(t, fresh, "t")
		fresh.Focus(fh, onerender.FocusOptions{FromKeyboard: true})
		fresh.SetSelectionRange(fh, len(typed), len(typed), false)
		if a, b := dump(p, kept), dump(fresh, nil); a != b {
			n := 0
			for n < len(a) && n < len(b) && a[n] == b[n] {
				n++
			}
			lo := max(n-80, 0)
			t.Fatalf("step %d (%q): facts differ near byte %d:\n%q\n%q", i, key, n, a[lo:min(n+80, len(a))], b[lo:min(n+80, len(b))])
		}
	}
}
