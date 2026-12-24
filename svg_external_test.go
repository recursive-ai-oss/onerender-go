package onerender

import (
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

func externalUseMarkup(t testing.TB, html string, file []byte) string {
	p := NewPage(Options{Width: 200, Height: 100, Fonts: loadTestFonts(t), BaseURL: "http://app.invalid/index.html", Resources: func(u string) ([]byte, bool) {
		return file, u == "http://app.invalid/icons.svg"
	}})
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		return ""
	}
	if err := p.LoadDocument(doc); err != nil {
		return ""
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		return ""
	}
	var b strings.Builder
	for i := range l.Len() {
		if d := l.SVGOf(i); d != nil {
			b.WriteString(d.Markup)
		}
	}
	return b.String()
}

// The content of a file a use element names is written into the drawing; a
// file of another origin, its style sheets and its scripts are not.
func TestUseOfAnotherFile(t *testing.T) {
	file := []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><style>rect{fill:red}</style><script>x()</script><linearGradient id="g"/><rect id="bar" width="4" height="2" fill="url(#g)"/></svg>`)
	got := externalUseMarkup(t, `<svg width="9" height="9"><use href="icons.svg#bar"/></svg>`, file)
	for _, want := range []string{`id="external0-bar"`, `url(#external0-g)`, `href="#external0-bar"`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	for _, not := range []string{"<style>", "<script>", "<body>"} {
		if strings.Contains(got, not) {
			t.Errorf("%s in %s", not, got)
		}
	}
	other := externalUseMarkup(t, `<svg width="9" height="9"><use href="http://other.invalid/icons.svg#bar"/></svg>`, file)
	if strings.Contains(other, "external0") {
		t.Errorf("a file of another origin was read: %s", other)
	}
}

// A use element finds an element of another drawing of the same document.
func TestUseOfAnotherDrawing(t *testing.T) {
	got := externalUseMarkup(t, `<svg width="9" height="9"><use href="#dot"/></svg><svg width="9" height="9"><circle id="dot" r="4"/></svg>`, nil)
	if n := strings.Count(got, `id="dot"`); n != 2 || !strings.Contains(got, "<defs><circle") {
		t.Errorf("the circle is not among the first drawing's definitions: %s", got)
	}
}

func FuzzUseOfAnotherFile(f *testing.F) {
	f.Add(`<svg><rect id="a" width="4" height="2"/></svg>`, "icons.svg#a")
	f.Add(`<svg><g id="a"><use href="#a" fill="url(#a)"/></g>`, "icons.svg#a")
	f.Add("<svg id=\"\x01\"><svg><![CDATA[<]]>", "icons.svg#\x01")
	f.Fuzz(func(t *testing.T, file, ref string) {
		if len(file) > 1<<12 || len(ref) > 1<<8 {
			return
		}
		ref = strings.NewReplacer(`"`, "", "<", "", ">", "").Replace(ref)
		html := `<svg width="9" height="9"><use href="` + ref + `"/></svg>`
		if a, b := externalUseMarkup(t, html, []byte(file)), externalUseMarkup(t, html, []byte(file)); a != b {
			t.Errorf("two runs differ:\n%s\n%s", a, b)
		}
	})
}
