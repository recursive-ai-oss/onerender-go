package render_test

import (
	"testing"

	"recursiveai.org/go/onerender/render"
)

// In an XML document a type selector matches the element name exactly as
// written, so an upper-case selector does not reach a lower-case element.
func TestXMLTypeSelectorsAreCaseSensitive(t *testing.T) {
	const page = `<body style="margin:0"><div>x</div></body>`
	const css = `body{background:white}DIV{background:red;height:20px}`
	red := func(xml bool) bool {
		img, err := render.HTML(page, css, render.Options{Width: 40, Height: 30, XML: xml})
		if err != nil {
			t.Fatal(err)
		}
		c := img.NRGBAAt(2, 2)
		return c.R == 255 && c.G == 0
	}
	if !red(false) {
		t.Error("HTML: the upper-case selector should match")
	}
	if red(true) {
		t.Error("XML: the upper-case selector should not match")
	}
}
