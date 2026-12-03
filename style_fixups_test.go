package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

func loadTest(t *testing.T, html string) (*Page, *onehtml.Document) {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: 400, Height: 300})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	return p, doc
}

func resolvedOf(t *testing.T, html, tag, prop string) string {
	t.Helper()
	p, doc := loadTest(t, html)
	for n := range doc.DocumentElement().Descendants() {
		if n.Kind() == onehtml.ElementNode && n.Name() == tag {
			v, _ := p.ResolvedValue(p.NodeOf(n), "", prop)
			return v
		}
	}
	t.Fatalf("no <%s>", tag)
	return ""
}

func TestResolvedShorthandsTheCascadeLeavesUnexpanded(t *testing.T) {
	cases := []struct{ style, prop, want string }{
		{"columns:3 100px", "column-count", "3"},
		{"columns:3 100px", "column-width", "100px"},
		{"columns:100px 3", "column-count", "3"},
		{"columns:auto 120px", "column-count", "auto"},
		{"grid-area:a / b", "grid-row-end", "a"},
		{"grid-area:a / b", "grid-column-end", "b"},
		{"grid-area:span 2 / 1 / 4", "grid-column-end", "auto"},
		{"grid-row:-1", "grid-row-end", "auto"},
		{"grid-column:2 / span 2", "grid-column-end", "span 2"},
		{"flex:1", "flex-basis", "0%"},
		{"page:\"x\"", "page", "auto"},
		{"align-items:anchor-center", "align-items", "normal"},
		{"transition-timing-function:linear(0, 0.5, 1)", "transition-timing-function", "linear(0 0%, 0.5 50%, 1 100%)"},
		{"transition-timing-function:linear(0, 1 20% 60%, 1)", "transition-timing-function", "linear(0 0%, 1 20%, 1 60%, 1 100%)"},
		{"object-position:calc(5px + 10%) 0", "object-position", "calc(10% + 5px) 0px"},
		{"word-spacing:10%", "word-spacing", "10%"},
	}
	for _, c := range cases {
		got := resolvedOf(t, `<div style="`+c.style+`">x</div>`, "div", c.prop)
		if got != c.want {
			t.Errorf("%s: %s = %q, want %q", c.style, c.prop, got, c.want)
		}
	}
}

func TestBorderWidthInheritedFromParentWithoutStyle(t *testing.T) {
	// The parent's own style is none, so its computed width is 0; the child
	// inherits the specified width and shows it once it has a style.
	html := `<div><span style="border-top-width:inherit;border-top-style:solid">x</span></div>`
	if got := resolvedOf(t, html, "span", "border-top-width"); got != "3px" {
		t.Errorf("border-top-width = %q, want 3px", got)
	}
}

func TestZeroPercentStaysPercent(t *testing.T) {
	l, ok := ParseLength("0%")
	if !ok || l.Kind != LengthPercent || l.Pct != 0 {
		t.Fatalf("ParseLength(0%%) = %+v, %v", l, ok)
	}
	if l, _ := ParseLength("calc(0% + 0px)"); l.Kind == LengthPercent {
		t.Errorf("calc(0%% + 0px) must fold to px, got %+v", l)
	}
}

func TestTextSourceMap(t *testing.T) {
	st := NewStyle()
	// two collapsed spaces keep the first one's offset; an astral character
	// takes two UTF-16 units
	m := textSourceMap("a  \U0001F600b", st, textFlags(false, false))
	if m[0] != 0 || m[1] != 1 {
		t.Fatalf("map = %v", m)
	}
	// a(0) space(1) space(2, collapsed away) emoji(3, 4) b(5)
	if got := m[len(m)-2]; got != 5 {
		t.Errorf("offset of b = %d, want 5 (map %v)", got, m)
	}
	st.TextTransform = TextTransformUppercase
	m = textSourceMap("aß", st, textFlags(false, false))
	if len(m) != 4 || m[1] != 1 || m[2] != 1 {
		t.Errorf("ß maps both output bytes to its offset: %v", m)
	}
}

func TestStackingContextDescendantOfZIndexAutoBelongsToParentContext(t *testing.T) {
	// The inner box has z-index -1 inside a positioned box with z-index auto:
	// it paints in the root context, below that box's background.
	html := `<body style="margin:0"><div id=c style="position:absolute;left:0;top:0;width:100px;height:100px;background:#ddd"><div id=k style="position:absolute;left:10px;top:10px;width:50px;height:50px;z-index:-1"></div></div></body>`
	p, doc := loadTest(t, html)
	p.Layout()
	got := p.ElementFromPoint(20, 20)
	for n := range doc.DocumentElement().Descendants() {
		if a, ok := n.Attribute("id"); ok && a.Value() == "c" {
			if p.NodeOf(n) != got {
				t.Errorf("element at (20,20) is <%s>, want the outer div", p.Tag(got))
			}
			return
		}
	}
	t.Fatal("no #c")
}
