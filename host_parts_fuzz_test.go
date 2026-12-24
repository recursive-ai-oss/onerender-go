package onerender

import (
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// Any declarations on the styled parts of a control or a scroll bar, and any
// registration, lay out and paint without a panic and the same twice.
func FuzzStyledParts(f *testing.F) {
	f.Add("width:24px;height:10px", "background:#357;border:4px solid;border-radius:12px", "<length>", "4px")
	f.Add("width:1e9px;height:-1px", "width:100%;height:1e30px;border:1e9px solid", "*", "a}b")
	f.Add("display:none", "padding:1e20px;zoom:1e9", "<color> | none", "\"")
	f.Fuzz(func(t *testing.T, bar, part, syntax, initial string) {
		if len(bar)+len(part)+len(syntax)+len(initial) > 1<<10 || strings.ContainsAny(bar+part, "<>{}") {
			return
		}
		html := `<style>.s{width:90px;height:60px;overflow:auto}.s>div{height:200px;width:var(--x)}::-webkit-scrollbar{` + bar +
			`}::-webkit-scrollbar-thumb{` + part + `}::-webkit-color-swatch{` + part + `}::-webkit-color-swatch-wrapper{` + bar +
			`}input{height:auto}</style><div class=s><div></div></div><input type=color>`
		run := func() string {
			p := NewPage(Options{Width: 200, Height: 150, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
			doc, err := onehtml.ParseBytes([]byte(html))
			if err != nil || p.LoadDocument(doc) != nil {
				return ""
			}
			_ = p.RegisterProperties([]onehtml.PropertyRegistration{{Name: "--x", Syntax: syntax, InitialValue: initial}})
			p.Layout()
			p.IsOverScrollbar(85, 30)
			p.Paint(NewDisplayList(), PaintOptions{})
			return dumpGeometry(p)
		}
		if a, b := run(), run(); a != b {
			t.Errorf("two runs differ:\n%s\n%s", a, b)
		}
	})
}
