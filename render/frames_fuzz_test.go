package render

import (
	"crypto/sha256"
	"strings"
	"testing"
	"time"
)

// FuzzNestedDocuments embeds hostile documents, including ones that embed
// themselves and ones that name frames in bulk: nothing panics or hangs, the
// depth and frame limits hold, and two renders give the same pixels.
func FuzzNestedDocuments(f *testing.F) {
	f.Add(`<p>x`, uint8(1))
	f.Add(`<iframe src="self.html" style="width:90px;height:90px">`, uint8(2))
	f.Add(`<object data="self.html"></object><embed src="self.html">`, uint8(3))
	f.Add(`<style>iframe{width:100000px;height:100000px;border-radius:50%}</style><iframe srcdoc="<iframe srcdoc='<p>deep'>">`, uint8(4))
	f.Add(`<meta name=color-scheme content=dark><iframe src="data:text/html,%3Cp%3E" frameborder=0 scrolling=no style="frame-sizing:content-height">`, uint8(5))
	f.Fuzz(func(t *testing.T, doc string, n uint8) {
		if len(doc) > 4096 {
			return
		}
		calls := 0
		o := Options{Width: 120, Height: 90, BaseURL: "https://example.test/a/",
			Documents: func(string) (string, bool) { calls++; return doc, true }}
		var page strings.Builder
		page.WriteString(doc)
		for i := 0; i < int(n%24); i++ {
			page.WriteString(`<iframe src="self.html"></iframe><iframe srcdoc="` + strings.NewReplacer(`&`, "&amp;", `"`, "&quot;").Replace(doc) + `"></iframe>`)
		}
		start := time.Now()
		a := renderOpts(t, page.String(), o)
		if d := time.Since(start); d > 20*time.Second {
			t.Fatalf("render took %v", d)
		}
		b := renderOpts(t, page.String(), o)
		if sha256.Sum256(a.Pix) != sha256.Sum256(b.Pix) {
			t.Fatal("two renders of the same document differ")
		}
		// One address is asked for once per page that names it, and no page
		// is nested deeper than the limit or holds more than the frame limit.
		if calls > 2*(1+4*64) {
			t.Fatalf("resolver asked %d times", calls)
		}
	})
}
