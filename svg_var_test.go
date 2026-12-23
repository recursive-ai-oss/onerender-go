package onerender

import (
	"strings"
	"testing"
)

func svgAttrMarkup(t *testing.T, html string) string {
	t.Helper()
	p := newTestPage(t, html, 300, 200)
	m, ok := svgMarkupStyled(p.tree, byID(t, p, "s"), p.svgCascade, p.svgClipDefs)
	if !ok {
		t.Fatal("no markup")
	}
	return m
}

// Presentation attributes are CSS: what the renderer cannot read in them is
// replaced by what the cascade computed.
func TestSVGPresentationAttributeValues(t *testing.T) {
	const root = `<style>:root{--a:#0f0;--k:black;--d:var(--a);--o:oklch(0.55 0.2 260);--w:30px;--u:30} .r{color:red}</style>`
	for _, c := range []struct{ body, want, not string }{
		{`<g fill="#0f0"><path fill="var(--d)"/></g>`, `<path fill="#0f0"`, "var("},
		{`<path fill="var(--k)"/>`, `<path fill="black"`, "var("},
		{`<path fill="var(--o)"/>`, `fill="rgba(28,105,227,1)"`, "oklch("},
		{`<g class="r"><path fill="currentColor"/></g>`, `<g class="r" style="color:rgb(255, 0, 0)"`, ""},
		{`<path opacity="calc(0.25 + 0.25)"/>`, `opacity="0.5"`, "calc("},
		{`<rect width="var(--w)" x="calc(10px + 5px)"/>`, `width="30px"`, "var("},
		{`<rect width="var(--u)" height="var(--none)"/>`, `<rect>`, "var("},
		{`<path transform="translate(var(--w), 0)"/>`, `<path>`, "translate"},
	} {
		m := svgAttrMarkup(t, root+`<svg id=s>`+c.body+`</svg>`)
		m = m[strings.Index(m, ">")+1:]
		if !strings.Contains(m, c.want) || c.not != "" && strings.Contains(m, c.not) {
			t.Errorf("%s:\n got %s\nwant %q without %q", c.body, m, c.want, c.not)
		}
	}
}

// A changed custom property repaints the drawing that reads it from an
// attribute, as a page built with the new value paints it.
func TestSVGPresentationAttributeFollowsProperty(t *testing.T) {
	html := func(c, w string) string {
		return `<body style="margin:0;--c:` + c + `;--w:` + w + `" id=b><svg width="50" height="50"><rect fill="var(--c)" width="var(--w)" height="10"/><g fill="var(--c)"><path d="M0 20h9v9z"/></g></svg>`
	}
	drawn := func(p *Page) string {
		l := paintList(t, p)
		for i := range l.Items() {
			if d := l.SVGOf(i); d != nil {
				return d.Markup
			}
		}
		t.Fatal("no drawing")
		return ""
	}
	p := newTestPage(t, html("red", "10px"), 300, 200)
	before := drawn(p)
	ed := p.Document().Edit()
	if err := ed.SetAttribute(p.DOMNode(byID(t, p, "b")), "style", "margin:0;--c:blue;--w:20px"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	got, want := drawn(p), drawn(newTestPage(t, html("blue", "20px"), 300, 200))
	if got == before || got != want || !strings.Contains(want, `width="20px"`) {
		t.Fatalf("after the change\n got %s\nwant %s", got, want)
	}
}

// Style attributes and style rules take the same path as presentation
// attributes, for every colour the renderer cannot read.
func TestSVGDeclaredColours(t *testing.T) {
	const root = `<style>:root{--o:oklch(0.646 0.222 41.116)}.r{fill:var(--o)}.c{color:var(--o)}.s{stop-color:var(--o)}</style>`
	const o = `rgba(245,73,0,1)`
	for _, c := range []struct{ body, want string }{
		{`<path style="fill:oklch(0.646 0.222 41.116)"/>`, `style="fill:` + o},
		{`<path style="stroke:var(--o)"/>`, `style="stroke:` + o},
		{`<path class=r />`, `style="fill:` + o},
		{`<g class=c><path fill="currentColor"/></g>`, `style="color:` + o},
		{`<linearGradient><stop class=s /></linearGradient>`, `style="stop-color:` + o},
		{`<filter><feFlood style="flood-color:var(--o)"/></filter>`, `style="flood-color:` + o},
		{`<filter><feDiffuseLighting style="lighting-color:var(--o)"/></filter>`, `style="lighting-color:` + o},
		{`<path style="fill:Highlight"/>`, `style="fill:rgba(0,65,198,0.8)"`},
		{`<path fill="CanvasText"/>`, `style="fill:rgba(0,0,0,1)"`},
		{`<g style="color:red;fill:color-mix(in srgb, currentColor, white)"><path style="color:blue"/></g>`,
			`<path style="fill:rgba(128,128,255,1);color:rgb(0, 0, 255)">`},
	} {
		m := svgAttrMarkup(t, root+`<svg id=s>`+c.body+`</svg>`)
		if !strings.Contains(m, c.want) {
			t.Errorf("%s:\n got %s\nwant %q", c.body, m, c.want)
		}
	}
}

// var() in the size attributes of an outer svg sizes it.
func TestSVGOuterSizeAttributes(t *testing.T) {
	p := newTestPage(t, `<body style="--w:40px;--u:30"><svg id=a width="var(--w)" height="var(--w)"></svg><svg id=b width="var(--u)" height="var(--none, 25px)"></svg>`, 300, 200)
	for id, want := range map[string][2]float64{"a": {40, 40}, "b": {30, 25}} {
		if r, _ := p.BoundingClientRect(byID(t, p, id)); r.W != want[0] || r.H != want[1] {
			t.Errorf("%s: %v by %v, want %v", id, r.W, r.H, want)
		}
	}
}
