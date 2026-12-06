package onerender

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// Every <length> of these properties must resolve the same whatever unit
// spells it (CSS Values 4 section 6): 10px written in font-relative,
// root-relative, viewport units, calc() mixing them, or through var().
// The page is 100px wide, the root font is 16px and the element's is 16px.
func TestRelativeUnitsResolveLikePx(t *testing.T) {
	spellings := map[string]string{
		"em":      "0.625em",
		"rem":     "0.625rem",
		"vw":      "10vw",
		"vh":      "10vh",
		"calc":    "calc(0.5rem + 2px)",
		"var":     "var(--r)",
		"varcalc": "calc(var(--r) - 2px + 2px)",
	}
	// Each template uses X wherever a length goes.
	props := map[string]string{
		"border-radius":               "border-radius:X",
		"border-radius slash":         "border-radius:X / X",
		"border-radius two":           "border-radius:X 3px",
		"border-radius longhand":      "border-bottom-right-radius:X",
		"border-radius longhand pair": "border-top-left-radius:X X",
		"outline-offset":              "outline:2px solid red;outline-offset:X",
		"outline-width":               "outline:X solid red",
		"box-shadow":                  "box-shadow:X X X X red",
		"box-shadow inset":            "box-shadow:inset X X X red",
		"text-shadow":                 "text-shadow:X X X red",
		"border-image-width":          "border:solid 20px;border-image:linear-gradient(red,blue) 10 / X",
		"border-image-outset":         "border:solid 20px;border-image:linear-gradient(red,blue) 10 / 5px / X",
		"clip-path inset":             "clip-path:inset(X round X)",
		"clip-path inset 4":           "clip-path:inset(X X X X round X X X X / X X X X)",
		"clip-path circle":            "clip-path:circle(X at X X)",
		"clip-path ellipse":           "clip-path:ellipse(X X at X X)",
		"clip-path polygon":           "clip-path:polygon(X X, 50% 50%, X 0)",
		"border-spacing":              "display:table;border-spacing:X",
		"text-indent":                 "text-indent:X",
		"letter-spacing":              "letter-spacing:X",
		"column-gap":                  "column-gap:X",
		"scroll-margin":               "scroll-margin:X",
		"scroll-padding":              "scroll-padding:X",
		"shape-margin":                "float:left;shape-margin:X",
		"mask-position":               "mask-image:linear-gradient(red,blue);mask-position:X X;mask-size:X X",
		"translate":                   "translate:X X",
		"transform":                   "transform:translate(X, X)",
		"transform-origin":            "transform-origin:X X",
		"perspective":                 "perspective:X",
		"offset-distance":             "offset-path:path('M0 0L100 0');offset-distance:X",
		"inset":                       "position:relative;top:X;left:X",
		"corner-shape":                "border-radius:X;corner-shape:bevel",
	}
	build := func(decl, x string) *Page {
		src := `<style>:root{--r:0.625rem} body{margin:0} #a{width:60px;height:60px;` + strings.ReplaceAll(decl, "X", x) + `}</style><div id=a>x</div>`
		return newTestPage(t, src, 100, 100)
	}
	for name, decl := range props {
		base := build(decl, "10px")
		want := base.Tree().Style(byID(t, base, "a"))
		for unit, x := range spellings {
			p := build(decl, x)
			got := p.Tree().Style(byID(t, p, "a"))
			if d := diffPath(reflect.ValueOf(got), reflect.ValueOf(want), ""); d != "" {
				t.Errorf("%s: %s differs from 10px at %s", name, unit, d)
			}
		}
	}
}

// diffPath names the first field in which a and b differ, or "".
func diffPath(a, b reflect.Value, path string) string {
	if a.Kind() == reflect.Pointer || a.Kind() == reflect.Interface {
		if a.IsNil() || b.IsNil() {
			if a.IsNil() != b.IsNil() {
				return path
			}
			return ""
		}
		return diffPath(a.Elem(), b.Elem(), path)
	}
	if a.Type() == reflect.TypeOf(Length{}) && a.CanInterface() {
		x, y := a.Interface().(Length), b.Interface().(Length)
		if x.Kind == y.Kind && x.Kind == LengthAuto || x.Resolve(200) == y.Resolve(200) && x.Resolve(50) == y.Resolve(50) {
			return ""
		}
		return path
	}
	switch a.Kind() {
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			if n := a.Type().Field(i).Name; n == "src" || n == "ClipPath" || n == "Transform" {
				// The class a style shares and the text a shape or transform
				// was written as differ by spelling; their parsed forms are compared.
				continue
			}
			if d := diffPath(a.Field(i), b.Field(i), path+"."+a.Type().Field(i).Name); d != "" {
				return d
			}
		}
		return ""
	case reflect.Slice, reflect.Array:
		if a.Len() != b.Len() {
			return path + ".len"
		}
		for i := 0; i < a.Len(); i++ {
			if d := diffPath(a.Index(i), b.Index(i), path+"["+string(rune('0'+i%10))+"]"); d != "" {
				return d
			}
		}
		return ""
	}
	if fmt.Sprint(a) != fmt.Sprint(b) {
		return path
	}
	return ""
}
