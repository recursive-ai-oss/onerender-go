package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

// Restyling any element of a page with controls, markers, counters and
// generated content by any of a set of declarations gives the layout a fresh
// page gets, whether the pass that brings controls and generated content up to
// date looks at every element or at the restyled ones alone.
func TestRestyleEqualsFreshPageWithControlsAndGeneratedContent(t *testing.T) {
	const src = `<style>
ol{counter-reset:k} li::before{counter-increment:k;content:counter(k) ". "}
p::after{content:" (" attr(data-n) ")"} q{quotes:"<" ">"}
button:focus-visible{outline:2px solid blue}
</style><body style="margin:4px">
<ol><li>one<li>two<ul><li>nested</ul><li>three</ol>
<p data-n=1>para <q>quoted <q>inner</q></q></p>
<form><input value="text"><input type=checkbox checked><textarea>area
text</textarea><select><option>a<option selected>b</select><button>go</button>
<input type=range value=30><progress value=3 max=10></progress><input type=date value="2024-03-05"></form>
<details open><summary>sum</summary>body</details>
<div style="display:flex"><span>a</span><input value="flex"></div></body>`
	decls := []string{
		"background:#fed", "border-left:5px solid red", "outline:3px solid green", "opacity:0.5",
		"color:#a00", "display:none", "counter-increment:k 3", "font-size:24px", "list-style:square",
		"padding:7px", "content:'x'", "direction:rtl", "width:120px", "text-transform:uppercase",
	}
	count := 0
	for range parseHTML(t, src).DocumentElement().Descendants() {
		count++
	}
	step := 1
	if testing.Short() {
		step = 4
	}
	for k := 0; k < count; k += step {
		for _, d := range decls {
			edit := func(ed *onehtml.Editor, doc *onehtml.Document) {
				i := 0
				for c := range doc.DocumentElement().Descendants() {
					if i == k {
						if c.Kind() == onehtml.ElementNode {
							_ = ed.SetAttribute(c, "style", d)
						}
						return
					}
					i++
				}
			}
			if diff := editDiff(t, src, edit); diff != "" {
				t.Fatalf("element %d, %q: %s", k, d, diff)
			}
		}
	}
}
