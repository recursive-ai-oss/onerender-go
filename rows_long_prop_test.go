package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

var longRowClasses = []string{"", "", "", "tall", "text", "mar", "bd", "rel", "fix", "none", "cl", "pad", "bold", "ab"}

func longRowsDoc(rows []string, holder string) string {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0"><style>
.r{height:20px;margin:0}.tall{height:33px}.text{height:auto;width:120px}.mar{margin:3px 0 7px}.bd{border:2px solid #369;margin:1px 0}
.rel{position:relative;top:3px}.fix{width:300px;height:21px;overflow:hidden}.none{display:none}.cl{clear:both}.pad{padding:4px 0;height:auto}
.bold{font-weight:bold;height:auto}.ab{position:absolute;left:10px;top:5px}.fl{float:left;height:10px}</style>`)
	sb.WriteString(holder)
	for _, r := range rows {
		sb.WriteString(r)
	}
	sb.WriteString(`</div><p>after</p>`)
	return sb.String()
}

// Rows added to, dropped from and changed in a long block leave the page a
// fresh page makes, whether or not the layout carries the rows around the edit
// over from the last one.
func TestLongBlockRowEditsEqualFresh(t *testing.T) {
	seeds := 12
	if testing.Short() {
		seeds = 6
	}
	holders := []string{
		`<div id=o>`,
		`<div id=o style="padding:5px 3px;border:1px solid red">`,
		`<div id=o style="height:900px;overflow:auto">`,
		`<div id=o style="display:flow-root;margin:9px">`,
	}
	carried := 0
	for _, dpr := range []float64{1, 1.5} {
		for seed := int64(1); seed <= int64(seeds); seed++ {
			t.Run(fmt.Sprintf("dpr%v/%d", dpr, seed), func(t *testing.T) {
				rnd := rand.New(rand.NewSource(seed))
				holder := holders[int(seed)%len(holders)]
				calm := seed%2 == 0      // only plain rows, which a layout can carry over
				fixedRows := seed%3 == 0 // rows of a fixed size, which a layout of the row alone starts from a record
				mk := func() string {
					cl := ""
					if !calm {
						cl = longRowClasses[rnd.Intn(len(longRowClasses))]
					}
					if fixedRows {
						cl = "fix"
					}
					body := fmt.Sprintf("row %d", rnd.Intn(1000))
					if cl == "text" || cl == "pad" || cl == "bold" {
						body = strings.Repeat("word ", 1+rnd.Intn(30))
					}
					return fmt.Sprintf(`<div class="r %s">%s</div>`, cl, body)
				}
				var rows []string
				for range 90 + rnd.Intn(80) {
					rows = append(rows, mk())
				}
				doc := parseHTML(t, longRowsDoc(rows, holder))
				fonts := loadTestFonts(t)
				mkPage := func(d *onehtml.Document) *Page {
					p := NewPage(Options{Width: 400, Height: 300, DevicePixelRatio: dpr, Fonts: fonts})
					if err := p.LoadDocument(d); err != nil {
						t.Fatal(err)
					}
					p.Layout()
					return p
				}
				inc := mkPage(doc)
				kept := NewDisplayList()
				if err := inc.Paint(kept, PaintOptions{}); err != nil {
					t.Fatal(err)
				}
				for step := 0; step < 25; step++ {
					o := doc.ElementByID("o")
					var kids []onehtml.Node
					for c := o.FirstChild(); c.Valid(); c = c.NextSibling() {
						if c.Kind() == onehtml.ElementNode {
							kids = append(kids, c)
						}
					}
					ed := doc.Edit()
					what := ""
					for range 1 + rnd.Intn(3) {
						if len(kids) == 0 {
							_ = ed.AppendHTML(o, mk())
							continue
						}
						k := kids[rnd.Intn(len(kids))]
						switch rnd.Intn(8) {
						case 0, 1:
							_ = ed.InsertHTMLBefore(k, mk())
							what += " insert"
						case 2:
							_ = ed.Remove(k)
							what += " remove"
						case 3:
							_ = ed.AppendHTML(o, mk())
							what += " append"
						case 4:
							other := kids[rnd.Intn(len(kids))]
							if other != k {
								html := k.OuterHTML()
								_ = ed.Remove(k)
								_ = ed.InsertHTMLBefore(other, html)
								what += " move"
							}
						case 5:
							if !calm {
								_ = ed.SetAttribute(k, "class", "r "+longRowClasses[rnd.Intn(len(longRowClasses))])
								what += " class"
							}
						case 6:
							if fc := k.FirstChild(); fc.Valid() && fc.Kind() == onehtml.TextNode {
								_ = ed.ReplaceText(fc, strings.Repeat("edited ", 1+rnd.Intn(12)))
								what += " text"
							}
						default:
							_ = ed.Remove(k)
							if len(kids) > 1 {
								_ = ed.InsertHTMLBefore(kids[0], mk())
							}
							what += " head"
						}
					}
					cs := ed.Commit()
					if cs == nil || cs.New == nil {
						continue
					}
					doc = cs.New
					if _, err := inc.Update(doc, cs); err != nil {
						t.Fatalf("step %d: %v", step, err)
					}
					inc.Layout()
					if err := inc.Paint(kept, PaintOptions{}); err != nil {
						t.Fatal(err)
					}
					fresh := mkPage(doc)
					if a, b := dumpGeometry(inc), dumpGeometry(fresh); a != b {
						t.Fatalf("step %d (%s): geometry differs from a fresh page\n%s", step, what, firstDiff(a, b))
					}
					fl := NewDisplayList()
					if err := fresh.Paint(fl, PaintOptions{}); err != nil {
						t.Fatal(err)
					}
					if a, b := paintSignature(kept), paintSignature(fl); a != b {
						t.Fatalf("step %d (%s): the list differs from a fresh page's\n%s", step, what, firstDiff(a, b))
					}
					// A second edit that only changes the text of a row, which a layout of
					// that row alone does from what the layout before it recorded.
					var rows2 []onehtml.Node
					for c := doc.ElementByID("o").FirstChild(); c.Valid(); c = c.NextSibling() {
						if c.Kind() == onehtml.ElementNode {
							rows2 = append(rows2, c)
						}
					}
					if len(rows2) > 0 {
						k := rows2[rnd.Intn(len(rows2))]
						if fc := k.FirstChild(); fc.Valid() && fc.Kind() == onehtml.TextNode {
							ed2 := doc.Edit()
							_ = ed2.ReplaceText(fc, strings.Repeat("again ", 1+rnd.Intn(9)))
							if cs2 := ed2.Commit(); cs2 != nil && cs2.New != nil {
								doc = cs2.New
								if _, err := inc.Update(doc, cs2); err != nil {
									t.Fatalf("step %d: %v", step, err)
								}
								inc.Layout()
								if err := inc.Paint(kept, PaintOptions{}); err != nil {
									t.Fatal(err)
								}
								fresh2 := mkPage(doc)
								if a, b := dumpGeometry(inc), dumpGeometry(fresh2); a != b {
									t.Fatalf("step %d (%s, then a text edit): geometry differs from a fresh page\n%s", step, what, firstDiff(a, b))
								}
							}
						}
					}
				}
				carried += inc.rowsCarried
				if calm && inc.rowsCarried == 0 {
					t.Errorf("no layout carried rows over")
				}
			})
		}
	}
	t.Logf("layouts that carried rows over: %d", carried)
}
