package onerender

import "testing"

// A longhand and the shorthand it belongs to in one rule or style attribute
// are ranked by their order of appearance (CSS Cascade 4 section 6.4).
func TestShorthandLonghandOrder(t *testing.T) {
	cases := []struct{ style, prop, want string }{
		{"text-emphasis: filled circle; text-emphasis-color: red", "text-emphasis-color", "rgb(255, 0, 0)"},
		{"text-emphasis-color: red; text-emphasis: filled circle", "text-emphasis-color", "rgb(0, 128, 0)"},
		{"text-emphasis: filled circle; text-emphasis-color: inherit", "text-emphasis-color", "rgb(0, 128, 0)"},
		{"text-emphasis-style: triangle; text-emphasis: filled circle", "text-emphasis-style", "filled circle"},
		{"text-emphasis: filled circle; text-emphasis-style: triangle", "text-emphasis-style", "triangle"},
		{"border-radius: 10px; border-top-left-radius: 2px", "border-top-left-radius", "2px"},
		{"border-top-left-radius: 2px; border-radius: 10px", "border-top-left-radius", "10px"},
		{"overflow: hidden; overflow-x: scroll", "overflow-x", "scroll"},
		{"overflow-x: scroll; overflow: hidden", "overflow-x", "hidden"},
		{"columns: 3 20px; column-count: 5", "column-count", "5"},
		{"column-count: 5; columns: 3 20px", "column-count", "3"},
		{"column-width: 50px; columns: 3 20px", "column-width", "20px"},
		{"columns: 3 20px; column-width: 50px", "column-width", "50px"},
		{"grid-area: 1 / 2 / 3 / 4; grid-row-start: 5", "grid-row-start", "5"},
		{"grid-row-start: 5; grid-area: 1 / 2 / 3 / 4", "grid-row-start", "1"},
		{"grid-row: 1 / 2; grid-row-end: 7", "grid-row-end", "7"},
		{"grid-row-end: 7; grid-row: 1 / 2", "grid-row-end", "2"},
		{"place-content: center; align-content: end", "align-content", "end"},
		{"align-content: end; place-content: center", "align-content", "center"},
		{"gap: 4px; row-gap: 9px", "row-gap", "9px"},
		{"row-gap: 9px; gap: 4px", "row-gap", "4px"},
		{"mask: none; mask-mode: luminance", "mask-mode", "luminance"},
		{"mask-mode: luminance; mask: none", "mask-mode", "match-source"},
		{"border-image: none; border-image-slice: 5", "border-image-slice", "5"},
		{"border-image-slice: 5; border-image: none", "border-image-slice", "100%"},
		{"font: 12px serif; font-size: 20px", "font-size", "20px"},
		{"font-size: 20px; font: 12px serif", "font-size", "12px"},
		{"inset: 3px; top: 8px", "top", "8px"},
		{"top: 8px; inset: 3px", "top", "3px"},
		{"scroll-margin: 3px; scroll-margin-top: 8px", "scroll-margin-top", "8px"},
		{"scroll-margin-top: 8px; scroll-margin: 3px", "scroll-margin-top", "3px"},
		{"overscroll-behavior: contain; overscroll-behavior-x: auto", "overscroll-behavior-x", "auto"},
		{"overscroll-behavior-x: auto; overscroll-behavior: contain", "overscroll-behavior-x", "contain"},
		{"list-style: square; list-style-type: disc", "list-style-type", "disc"},
		{"list-style-type: disc; list-style: square", "list-style-type", "square"},
		{"text-decoration: underline; text-decoration-color: red", "text-decoration-color", "rgb(255, 0, 0)"},
		{"text-decoration-color: red; text-decoration: underline", "text-decoration-color", "rgb(0, 128, 0)"},
		{"outline: 2px solid; outline-color: red", "outline-color", "rgb(255, 0, 0)"},
		{"outline-color: red; outline: 2px solid", "outline-color", "rgb(0, 128, 0)"},
		{"flex: 1; flex-grow: 3", "flex-grow", "3"},
		{"flex-grow: 3; flex: 1", "flex-grow", "1"},
		{"transition: all 2s; transition-duration: 5s", "transition-duration", "5s"},
		{"transition-duration: 5s; transition: all 2s", "transition-duration", "2s"},
		{"animation: a 2s; animation-duration: 5s", "animation-duration", "5s"},
		{"animation-duration: 5s; animation: a 2s", "animation-duration", "2s"},
		{"background: red; background-color: blue", "background-color", "rgb(0, 0, 255)"},
		{"background-color: blue; background: red", "background-color", "rgb(255, 0, 0)"},
		{"border: 1px solid; border-top-width: 5px", "border-top-width", "5px"},
		{"border-top-width: 5px; border: 1px solid", "border-top-width", "1px"},
		{"margin: 1px; margin-left: 7px", "margin-left", "7px"},
		{"margin-left: 7px; margin: 1px", "margin-left", "1px"},
		{"text-wrap: nowrap; text-wrap-mode: wrap", "text-wrap-mode", "wrap"},
		{"text-wrap-mode: wrap; text-wrap: nowrap", "text-wrap-mode", "nowrap"},
		{"white-space: nowrap; white-space-collapse: preserve", "white-space-collapse", "preserve"},
		{"white-space-collapse: preserve; white-space: nowrap", "white-space-collapse", "collapse"},
		{"font-variant: small-caps; font-variant-caps: normal", "font-variant-caps", "normal"},
		{"font-variant-caps: normal; font-variant: small-caps", "font-variant-caps", "small-caps"},
		{"container: a / size; container-name: b", "container-name", "b"},
		{"container-name: b; container: a / size", "container-name", "a"},
		{"offset: none; offset-distance: 5px", "offset-distance", "5px"},
		{"mask-border: none; mask-border-slice: 5", "mask-border-slice", "5"},
		{"text-box: trim-both cap alphabetic; text-box-trim: none", "text-box-trim", "none"},
		{"position-try: flip-block; position-try-order: most-width", "position-try-order", "most-width"},
		{"line-clamp: 3; max-lines: 5", "max-lines", "5"},
		{"max-lines: 5; line-clamp: 3", "max-lines", "3"},
	}
	for _, c := range cases {
		for _, how := range []string{"attr", "rule"} {
			var src string
			if how == "attr" {
				src = `<div id=a style="color:green;` + c.style + `"><p id=b style="color:green"></p></div>`
			} else {
				src = `<style>#a{color:green;` + c.style + `}</style><div id=a><p id=b></p></div>`
			}
			p := newTestPage(t, src, 300, 200)
			got, ok := p.ResolvedValue(byID(t, p, "a"), "", c.prop)
			if !ok || got != c.want {
				t.Errorf("%s [%s]: %s = %q (%v), want %q", c.style, how, c.prop, got, ok, c.want)
			}
		}
	}
}

// text-emphasis-color: inherit after the text-emphasis shorthand takes the
// parent's colour; the same declarations the other way round reset it; two
// elements that differ only in the order never share a style.
func TestEmphasisShorthandOrderPaints(t *testing.T) {
	p := newTestPage(t, `<div style="text-emphasis-color:red;color:blue"><p id=a style="text-emphasis: filled circle; text-emphasis-color: inherit">x</p>
<p id=b style="text-emphasis-color: inherit; text-emphasis: filled circle">x</p>
<p id=c style="text-emphasis-color: green; text-emphasis: filled circle">x</p>
<p id=d style="text-emphasis: filled circle; text-emphasis-color: green">x</p></div>`, 300, 200)
	em := func(id string) EmphasisSpec { return p.tree.Style(byID(t, p, id)).Emph }
	if e := em("a"); !e.HasColor || e.Color != rgb8(255, 0, 0) || e.Mark == "" {
		t.Errorf("a: %+v, want the inherited red", e)
	}
	if e := em("b"); e.HasColor {
		t.Errorf("b: %+v, want currentcolor", e)
	}
	if e := em("c"); e.HasColor {
		t.Errorf("c: %+v, want currentcolor (the shorthand came last)", e)
	}
	if e := em("d"); !e.HasColor || e.Color != rgb8(0, 128, 0) {
		t.Errorf("d: %+v, want green", e)
	}
}

// The offset and text-box shorthands reach the engine whole: a longhand
// before one is reset by it, and one after it wins.
func TestWholeShorthandOrderTypedStyle(t *testing.T) {
	p := newTestPage(t, `<div id=a style="offset-path: path('M0 0 L10 10'); offset: none">x</div>
<div id=b style="offset: none; offset-path: path('M0 0 L10 10')">x</div>
<div id=c style="text-box-trim: none; text-box: trim-both cap alphabetic">x</div>
<div id=d style="text-box: trim-both cap alphabetic; text-box-trim: none">x</div>`, 300, 200)
	st := func(id string) *Style { return p.tree.Style(byID(t, p, id)) }
	if st("a").motion != nil || st("b").motion == nil {
		t.Errorf("offset order: a has path %v, b has path %v", st("a").motion != nil, st("b").motion != nil)
	}
	if st("c").TextBoxTrim == 0 || st("d").TextBoxTrim != 0 {
		t.Errorf("text-box order: c trim %v, d trim %v", st("c").TextBoxTrim, st("d").TextBoxTrim)
	}
}
