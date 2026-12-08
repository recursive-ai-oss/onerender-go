package onerender

import (
	"reflect"
	"strings"
	"testing"
)

// styleWithZoom returns the typed style of #x for a page whose element carries
// decl, with the unit-neutral fields (zoom itself and the cascade back
// reference) cleared so that two styles can be compared.
func styleWithZoom(t *testing.T, decl, parentFS string) *Style {
	t.Helper()
	p := newTestPage(t, `<body style="margin:0"><div style="display:block;position:relative;font-size:`+parentFS+`"><div id="x" style="`+decl+`">x</div></div>`, 800, 600)
	st := p.Tree().Style(byID(t, p, "x"))
	if st == nil {
		t.Fatal("no style")
	}
	c := *st
	c.zoom = 0
	if c.ClipPath != "" {
		// The text only says a clip exists; the shape is in Paint.Clip.
		c.ClipPath = "set"
	}
	return &c
}

// Zoom multiplies every absolute length of the element: the style under zoom 2
// equals the style of the same declarations written with doubled lengths.
func TestZoomScalesEveryLengthProperty(t *testing.T) {
	cases := []struct{ name, decl, doubled string }{
		{"width", "width:10px;height:calc(50% + 5px);min-width:3px;max-height:min(20px,50%)", ""},
		{"margin", "margin:1px 2px 3px 4px;padding:5px 6px 7px 8px", ""},
		{"inset", "position:absolute;top:1px;left:calc(100% - 4px);right:3px;bottom:5px", ""},
		{"border", "border:4px solid red;border-radius:5px 10px / 3px 6px", ""},
		{"text", "line-height:30px;letter-spacing:2px;word-spacing:3px;text-indent:7px;vertical-align:3px;tab-size:20px", ""},
		{"fontsize", "font-size:20px;line-height:1.5", "font-size:40px;line-height:1.5"},
		{"transform", "transform:translate(10px,20px) rotate(10deg);transform-origin:5px 6px;perspective:100px;perspective-origin:4px 8px", ""},
		{"matrix", "transform:matrix(1,0,0,1,10,20) translate(3px)", "transform:matrix(1,0,0,1,20,40) translate(6px)"},
		{"matrix3d", "transform:matrix3d(1,0,0,0,0,1,0,0,0,0,1,0,5,6,7,1)", "transform:matrix3d(1,0,0,0,0,1,0,0,0,0,1,0,10,12,14,1)"},
		{"calc-thickness", "text-decoration:underline;text-decoration-thickness:calc(2px * 2)", "text-decoration:underline;text-decoration-thickness:8px"},
		{"clip-inset", "clip-path:inset(3px 4px round 2px)", ""},
		{"clip-polygon", "clip-path:polygon(0 0, 10px 5px, 20px 30px)", ""},
		{"clip-circle", "clip-path:circle(10px at 5px 7px)", ""},
		{"clip-path", "clip-path:path('M 10 10 L 50 20 A 5 5 30 0 1 20 20 Z')", "clip-path:path('M 20 20 L 100 40 A 10 10 30 0 1 40 40 Z')"},
		{"shape-outside", "float:left;shape-outside:circle(10px at 5px 5px);shape-margin:4px", ""},
		{"columns", "column-width:50px;column-gap:7px;column-rule:3px solid red", ""},
		{"gap-rules", "display:grid;gap:5px;column-rule:3px solid red;row-rule:2px dashed blue;column-rule-width:1px 5px;column-rule-inset:4px 25%;row-rule-inset:3px", ""},
		{"flex", "display:flex;flex-basis:30px;row-gap:3px;column-gap:4px", ""},
		{"grid", "display:grid;grid-template-columns:10px minmax(5px,1fr) repeat(2,20px);grid-template-rows:fit-content(30px) 12px;grid-auto-rows:15px;gap:3px 4px", ""},
		{"shadows", "box-shadow:1px 2px 3px 4px red, inset 2px 2px 0 1px blue;text-shadow:1px 2px 3px green", ""},
		{"outline", "outline:3px solid blue;outline-offset:2px", ""},
		{"filter", "filter:blur(2px) drop-shadow(1px 2px 3px red);backdrop-filter:blur(4px)", ""},
		{"background", "background:linear-gradient(red 10px, blue 30px) 5px 6px / 10px 20px no-repeat", ""},
		{"radial", "background-image:radial-gradient(circle 20px at 10px 12px, red, blue)", ""},
		{"mask", "mask-size:10px 20px;mask-position:3px 4px;mask-image:linear-gradient(red 4px, blue 8px)", ""},
		{"table", "display:table;border-spacing:3px 5px", ""},
		{"object", "object-position:3px 4px;overflow-clip-margin:4px;overflow:clip", ""},
		{"decoration", "text-decoration:underline;text-decoration-thickness:3px;text-underline-offset:2px", ""},
		{"contain", "contain-intrinsic-width:30px;contain-intrinsic-height:40px;content-visibility:auto", ""},
		{"border-image", "border:6px solid red;border-image:linear-gradient(red,blue) 3 / 4px 5px / 2px 3px", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doubled := c.doubled
			if doubled == "" {
				doubled = scalePxLengths(c.decl, 2)
			}
			a := styleWithZoom(t, "zoom:2;"+c.decl, "10px")
			b := styleWithZoom(t, doubled, "20px")
			if !sameValue(reflect.ValueOf(a), reflect.ValueOf(b), 0) {
				t.Errorf("zoom 2 differs from doubled lengths")
				ra, rb := reflect.ValueOf(*a), reflect.ValueOf(*b)
				for i := 0; i < ra.NumField(); i++ {
					if ra.Type().Field(i).Name != "src" && !sameValue(ra.Field(i), rb.Field(i), 0) {
						t.Logf("field %s: %v vs %v", ra.Type().Field(i).Name, ra.Field(i), rb.Field(i))
					}
				}
			}
		})
	}
}

// The effective zoom is the product along the ancestors, and an inherited
// value is the parent's computed length, zoomed again by the child's own
// effective zoom (CSS Viewport 1, zoom).
func TestZoomEffectiveAndInherited(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id="a" style="zoom:2;width:100px;height:10px">
<div id="b" style="zoom:150%;width:inherit;height:10px"></div>
<div id="c" style="width:50px;height:1em;font-size:10px"></div>
<div id="d" style="zoom:normal;width:7px;height:10px"></div></div>`, 800, 600)
	for id, want := range map[string]float64{"a": 200, "b": 100 * 2 * 1.5, "c": 100, "d": 14} {
		if got := rectOf(t, p, id).W; got != want {
			t.Errorf("#%s width %v, want %v", id, got, want)
		}
	}
	if got := rectOf(t, p, "c").H; got != 20 {
		t.Errorf("#c height %v, want 20 (1em of a 10px font at zoom 2)", got)
	}
}

func TestZoomText(t *testing.T) {
	small := newTestPage(t, `<body style="margin:0"><span id="s" style="font:20px Ahem">XX</span>`, 800, 600)
	big := newTestPage(t, `<body style="margin:0"><span id="s" style="zoom:2;font:20px Ahem">XX</span>`, 800, 600)
	w1, w2 := rectOf(t, small, "s").W, rectOf(t, big, "s").W
	if w1 != 40 || w2 != 80 {
		t.Errorf("widths %v and %v, want 40 and 80", w1, w2)
	}
}

func TestZoomOf(t *testing.T) {
	for in, want := range map[string]float64{"2": 2, "150%": 1.5, "normal": 1, "reset": 1, "0": 1, "-3": 1, "": 1, "abc": 1, "0.5": 0.5} {
		if got := zoomOf(in); got != want {
			t.Errorf("zoomOf(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestScaleSVGPath(t *testing.T) {
	got := scaleSVGPath("M1 2L3.5,4 a5 6 30 1 0 7 8z", 2)
	want := "M2 4L7,8 a10 12 30 1 0 14 16z"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := scaleSVGPath("M1e1-2", 2); !strings.HasPrefix(got, "M20") {
		t.Errorf("exponent: %q", got)
	}
}

// A container query reads the container's computed size: under zoom 2 a box
// laid out 200 px high is 100 px high to the query.
func TestZoomContainerQueryUsesUnzoomedSize(t *testing.T) {
	p := newTestPage(t, `<style>.c{container-type:size;width:100px;height:100px}
.k{height:10px;background:red}@container (height > 120px){.k{height:30px}}@container (height <= 120px){.k{height:20px}}</style>
<div class="c" style="zoom:2"><div class="k" id="k"></div></div>`, 800, 600)
	if h := rectOf(t, p, "k").H; h != 40 {
		t.Errorf("height %v, want 40 (the 20 px rule at zoom 2)", h)
	}
}

// The natural size of an image zooms with its element.
func TestZoomNaturalImageSize(t *testing.T) {
	const gif = "data:image/gif;base64,R0lGODlhCgAKAIAAAP8AAAAAACH5BAAAAAAALAAAAAAKAAoAAAIIhI+py+0PYysAOw=="
	p := newTestPage(t, `<body style="margin:0"><img id="a" src="`+gif+`"><img id="b" style="zoom:3" src="`+gif+`">`, 800, 600)
	if w := rectOf(t, p, "a").W; w != 10 {
		t.Skipf("the sample image has natural width %v", w)
	}
	if w := rectOf(t, p, "b").W; w != 30 {
		t.Errorf("zoomed image width %v, want 30", w)
	}
}

// An inline svg without a view box gets one of its unzoomed size, so its user
// units follow the zoom and percentages keep the author's basis.
func TestZoomInlineSVGViewBox(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><svg style="zoom:2" width="100" height="50"><rect width="50%" height="10"/></svg>`, 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if len(l.svgs) != 1 || !strings.Contains(l.svgs[0].Markup, `viewBox="0 0 100 50"`) {
		t.Fatalf("svg items %+v", l.svgs)
	}
}

// Relative units in a property read their own element's font size, then zoom.
func TestZoomRelativeUnitsAndKeywords(t *testing.T) {
	p := newTestPage(t, `<html style="font-size:1px"><body style="margin:0"><div id="a" style="zoom:10;contain:inline-size;contain-intrinsic-width:10rem;width:min-content;height:10px"><div style="width:10px"></div></div>
<div id="b" style="width:50px;height:50px;outline:5px solid blue;outline-offset:inset;zoom:2"></div>`, 800, 600)
	if w := rectOf(t, p, "a").W; w != 100 {
		t.Errorf("contain-intrinsic-width 10rem at zoom 10: %v, want 100", w)
	}
	if st := p.Tree().Style(byID(t, p, "b")); st.Paint.Outline.Offset != -10 {
		t.Errorf("outline-offset: inset = %v, want -10", st.Paint.Outline.Offset)
	}
}

// A calc() that reduces to one length is read where a plain length is.
func TestFoldPxCalcs(t *testing.T) {
	for in, want := range map[string]string{
		"drop-shadow(calc(5px * 2) 1px calc(2px + 3px) black)": "drop-shadow(10px 1px 5px black)",
		"calc(50% + 4px)": "calc(50% + 4px)",
		"4px":             "4px",
	} {
		if got := foldPxCalcs(in); got != want {
			t.Errorf("foldPxCalcs(%q) = %q, want %q", in, got, want)
		}
	}
}

// A resolved value is the computed, unzoomed length, while the box is laid out
// zoomed.
func TestZoomResolvedValuesAreUnzoomed(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id="a" style="zoom:2;width:100px;height:50px;margin-left:7px;padding:3px;font-size:10px;border:4px solid red"></div>`, 800, 600)
	id := byID(t, p, "a")
	if r := rectOf(t, p, "a"); r.W != 2*(100+6+8) {
		t.Fatalf("border box width %v", r.W)
	}
	for name, want := range map[string]string{"width": "100px", "height": "50px", "margin-left": "7px", "padding-top": "3px", "font-size": "10px", "border-top-width": "4px"} {
		if got, _ := p.ResolvedValue(id, "", name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
