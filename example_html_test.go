package onerender_test

import (
	"bytes"
	"fmt"

	"recursiveai.org/go/onerender/render"
)

// The shortest route from markup to a picture: render.PNG lays the page out
// with the default fonts and writes a PNG file. Everything else in this
// package is for programs that keep the page around.
func Example_htmlToPNG() {
	var png bytes.Buffer
	err := render.PNG(&png, `<h1>Invoice</h1><p>Total: 42</p>`, `body { font-family: sans-serif }`,
		render.Options{Width: 320, Height: 120, DevicePixelRatio: 2})
	fmt.Println(err, string(png.Bytes()[1:4]))
	// Output: <nil> PNG
}
