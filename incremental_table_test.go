package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// A table caches the layout of cells that did not change; edits to cells, rows
// and the table must still give what a full layout gives.

var incTableCellStyles = []string{
	"", "height:40px", "vertical-align:bottom", "vertical-align:middle;height:50px", "width:90px", "padding:7px",
	"border:3px solid", "white-space:nowrap", "font-size:22px", "text-align:right",
}
var incTableTexts = []string{"a", "bb", "a longer cell text that wraps in a narrow column", "", "x y z", "1234567890"}

func incTableDoc(r *rand.Rand) string {
	var sb strings.Builder
	sb.WriteString("<!doctype html><body style=\"margin:4px\"><table style=\"")
	sb.WriteString([]string{"", "border-collapse:collapse", "border-spacing:6px", "table-layout:fixed;width:300px", "width:100%"}[r.Intn(5)])
	sb.WriteString("\">")
	rows, cols := 2+r.Intn(4), 2+r.Intn(4)
	for i := 0; i < rows; i++ {
		sb.WriteString("<tr>")
		for j := 0; j < cols; j++ {
			span := ""
			if r.Intn(8) == 0 {
				span = " colspan=2"
			} else if r.Intn(10) == 0 {
				span = " rowspan=2"
			}
			fmt.Fprintf(&sb, "<td%s style=\"%s\">%s</td>", span, incTableCellStyles[r.Intn(len(incTableCellStyles))], incTableTexts[r.Intn(len(incTableTexts))])
		}
		sb.WriteString("</tr>")
	}
	sb.WriteString("</table></body>")
	return sb.String()
}

func incTableOp(r *rand.Rand, ed *onehtml.Editor, doc *onehtml.Document) {
	var tds, trs, texts []onehtml.Node
	for n := range doc.DocumentElement().Descendants() {
		switch {
		case n.Kind() == onehtml.ElementNode && n.Is("td"):
			tds = append(tds, n)
		case n.Kind() == onehtml.ElementNode && n.Is("tr"):
			trs = append(trs, n)
		case n.Kind() == onehtml.TextNode && n.Parent().Is("td"):
			texts = append(texts, n)
		}
	}
	switch k := r.Intn(7); {
	case k == 0 && len(texts) > 0:
		_ = ed.ReplaceText(texts[r.Intn(len(texts))], incTableTexts[r.Intn(len(incTableTexts))])
	case k == 1 && len(tds) > 0:
		_ = ed.SetAttribute(tds[r.Intn(len(tds))], "style", incTableCellStyles[r.Intn(len(incTableCellStyles))])
	case k == 2 && len(trs) > 0:
		_ = ed.SetAttribute(trs[r.Intn(len(trs))], "style", []string{"", "height:60px", "visibility:collapse", "font-size:20px"}[r.Intn(4)])
	case k == 3 && len(tds) > 0:
		_ = ed.Remove(tds[r.Intn(len(tds))])
	case k == 4 && len(trs) > 0:
		_ = ed.AppendHTML(trs[r.Intn(len(trs))], "<td style=\"height:30px\">new cell</td>")
	case k == 5:
		if t := doc.DocumentElement().LastChild().FirstChild(); t.Valid() {
			_ = ed.SetAttribute(t, "style", []string{"", "border-collapse:collapse", "width:250px", "border-spacing:3px", "font-size:18px"}[r.Intn(5)])
		}
	case k == 6 && len(tds) > 0:
		_ = ed.SetAttribute(tds[r.Intn(len(tds))], "colspan", []string{"1", "2", "3"}[r.Intn(3)])
	}
}

func TestIncrementalTables(t *testing.T) {
	seeds, sets := 300, 8
	if testing.Short() {
		seeds = 60
	}
	fonts := loadTestFonts(t)
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		doc := parseHTML(t, incTableDoc(r))
		w, h := 480.0, 360.0
		inc := NewPage(Options{Width: w, Height: h, Fonts: fonts})
		if err := inc.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		inc.Layout()
		for i := 0; i < sets; i++ {
			ed := doc.Edit()
			for k := 1 + r.Intn(2); k > 0; k-- {
				cur := ed.Pending()
				if cur == nil {
					cur = doc
				}
				incTableOp(r, ed, cur)
			}
			if !ed.HasPending() {
				ed.Discard()
				continue
			}
			cs := ed.Commit()
			doc = cs.New
			if _, err := inc.Update(doc, cs); err != nil {
				t.Fatal(err)
			}
			if r.Intn(4) == 0 {
				w = float64(300 + r.Intn(300))
				inc.SetViewport(w, h)
			}
			inc.Layout()
			full := NewPage(Options{Width: w, Height: h, Fonts: fonts})
			if err := full.LoadDocument(doc); err != nil {
				t.Fatal(err)
			}
			full.Layout()
			if a, b := dumpGeometry(inc), dumpGeometry(full); a != b {
				t.Fatalf("seed %d set %d: incremental table layout differs from a full layout\n%s\n%s", seed, i, firstDiff(a, b), doc.DocumentElement().OuterHTML())
			}
		}
	}
}
