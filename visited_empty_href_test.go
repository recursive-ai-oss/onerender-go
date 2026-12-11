package onerender

import (
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// A link with an empty href names the document itself, so it is visited when
// the document's own address is (a browser keeps the page it shows in its
// history), and color-mix() with currentcolor inside it reads the visited
// colour.
func TestVisitedEmptyHrefIsTheDocument(t *testing.T) {
	p := NewPage(Options{BaseURL: "http://example.test/x/y.html#top", Width: 300, Height: 100, Fonts: loadTestFonts(t)})
	doc := parseHTML(t, `<style>a:link{color:red}a:visited{color:green}span{background-color:color-mix(in srgb,currentcolor,white 75%)}</style><a href="" id=a><span>x</span></a>`)
	if err := p.LoadDocument(doc, onehtml.WithBaseURL("http://example.test/x/y.html#top")); err != nil {
		t.Fatal(err)
	}
	p.SetVisitedURLs([]string{"http://example.test/x/y.html"})
	p.Layout()
	// 25% green over 75% white
	if got := dumpList(p); !strings.Contains(got, "{0.75 0.87549 0.75 1}") {
		t.Fatalf("the span's background is not the mix with the visited green:\n%s", got)
	}
}
