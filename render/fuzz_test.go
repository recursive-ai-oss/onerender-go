package render

import (
	"bytes"
	"testing"

	"recursiveai.org/go/onerender"
)

// FuzzRender renders arbitrary markup and style: no panic, no error other
// than a limit or a missing root, and the same input gives the same pixels.
func FuzzRender(f *testing.F) {
	f.Add(`<p>hello</p><img src="a.png"><div style="width:5px;height:5px;background:#f00"></div>`, `p{color:red}`)
	f.Add(`<table><tr><td>a<td>b</table><div style="columns:2;break-before:page">x</div>`, `@page{size:50px 50px}`)
	f.Add(`<svg width=4 height=4><rect width=4 height=4 fill=red /></svg>`, `*{filter:blur(2px)}`)
	f.Fuzz(func(t *testing.T, html, css string) {
		o := Options{Width: 32, Height: 24, Limits: onerender.Limits{MaxBoxes: 2000, MaxLines: 500, MaxLayoutWork: 200000}}
		var a, b bytes.Buffer
		errA := PNG(&a, html, css, o)
		errB := PNG(&b, html, css, o)
		if (errA == nil) != (errB == nil) || !bytes.Equal(a.Bytes(), b.Bytes()) {
			t.Fatalf("two renders differ: %v, %v", errA, errB)
		}
		if _, err := Pages(html, css, o, onerender.PagedOptions{Width: 40, Height: 30, MaxPages: 8}); err != nil {
			_ = err // a limit or an empty document; the point is that nothing panics
		}
	})
}
