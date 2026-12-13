package onerender

import (
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

func longTableDoc(rnd *rand.Rand, rows int, fixed bool, groups int) string {
	var sb strings.Builder
	lay := "border-spacing:2px"
	if fixed {
		lay += ";table-layout:fixed;width:600px"
	}
	fmt.Fprintf(&sb, `<!doctype html><body style="margin:0"><style>td{padding:2px 6px;border:1px solid #888}.tall{height:40px}.b{font-weight:bold}</style><p>before</p><table id=t style="%s">`, lay)
	per := rows / groups
	for g := 0; g < groups; g++ {
		fmt.Fprintf(&sb, `<tbody id=g%d>`, g)
		for i := 0; i < per; i++ {
			if g == 0 && i == 0 {
				// The widest cells of every column come first.
				sb.WriteString(`<tr id=first><td>wide cell one<td>wide cell number two<td>wide three<td>wide four</tr>`)
				continue
			}
			sb.WriteString(longTableRow(rnd))
		}
		sb.WriteString(`</tbody>`)
	}
	sb.WriteString(`</table><p>after</p>`)
	return sb.String()
}

func longTableRow(rnd *rand.Rand) string {
	words := []string{"a", "bb", "ccc", "dd ee", "x", "item 12", "n/a"}
	cell := func() string {
		s := words[rnd.Intn(len(words))]
		if rnd.Intn(6) == 0 {
			s = strings.Repeat(s+" ", 1+rnd.Intn(3))
		}
		cl := ""
		switch rnd.Intn(12) {
		case 0:
			cl = ` class=tall`
		case 1:
			cl = ` class=b`
		case 2:
			cl = ` style="vertical-align:middle"`
		case 3:
			cl = ` style="vertical-align:bottom;height:30px"`
		}
		return fmt.Sprintf("<td%s>%s", cl, s)
	}
	return "<tr>" + cell() + cell() + cell() + cell() + "</tr>"
}

// Rows added to, dropped from and changed in a long table leave the page a
// fresh page makes, whether the layout makes only those rows again or the
// whole table.
func TestLongTableRowEditsEqualFresh(t *testing.T) {
	seeds := 10
	if testing.Short() {
		seeds = 6
	}
	alone, carried := 0, 0
	for _, dpr := range []float64{1, 1.5} {
		for seed := int64(1); seed <= int64(seeds); seed++ {
			t.Run(fmt.Sprintf("dpr%v/%d", dpr, seed), func(t *testing.T) {
				rnd := rand.New(rand.NewSource(seed))
				fixed := seed%3 == 0
				groups := 1 + int(seed%3)
				doc := parseHTML(t, longTableDoc(rnd, 66+rnd.Intn(60), fixed, groups))
				fonts := loadTestFonts(t)
				mkPage := func(d *onehtml.Document) *Page {
					p := NewPage(Options{Width: 700, Height: 300, DevicePixelRatio: dpr, Fonts: fonts})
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
				rowsOf := func() []onehtml.Node {
					var rs []onehtml.Node
					for g := 0; g < groups; g++ {
						for c := doc.ElementByID(fmt.Sprintf("g%d", g)).FirstChild(); c.Valid(); c = c.NextSibling() {
							if c.Kind() == onehtml.ElementNode {
								rs = append(rs, c)
							}
						}
					}
					return rs
				}
				for step := 0; step < 30; step++ {
					rs := rowsOf()
					ed := doc.Edit()
					what := ""
					for range 1 + rnd.Intn(3) {
						k := rs[1+rnd.Intn(len(rs)-1)] // the first row sets the columns
						switch rnd.Intn(7) {
						case 0, 1:
							_ = ed.InsertHTMLBefore(k, longTableRow(rnd))
							what += " insert"
						case 2:
							_ = ed.Remove(k)
							what += " remove"
						case 3:
							g := doc.ElementByID(fmt.Sprintf("g%d", rnd.Intn(groups)))
							_ = ed.AppendHTML(g, longTableRow(rnd))
							what += " append"
						case 4, 5:
							cells := 0
							for c := k.FirstChild(); c.Valid(); c = c.NextSibling() {
								cells++
							}
							c := k.FirstChild()
							for i := rnd.Intn(cells); i > 0; i-- {
								c = c.NextSibling()
							}
							if fc := c.FirstChild(); fc.Valid() && fc.Kind() == onehtml.TextNode {
								_ = ed.ReplaceText(fc, []string{"q", "rr rr", "wide cell one", "a much wider cell than the first row has anywhere"}[rnd.Intn(4)])
								what += " text"
							}
						default:
							_ = ed.SetAttribute(k, "style", []string{"height:50px", "", "background:#def"}[rnd.Intn(3)])
							what += " style"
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
					if d := fragDiff(inc.root, fresh.root, ""); d != "" {
						ki, kf := keepOf(inc.rootBox), keepOf(fresh.rootBox)
						msg := ""
						if ki != nil && kf != nil {
							for i := range ki.rowH {
								if i < len(kf.rowH) && ki.rowH[i] != kf.rowH[i] {
									msg = fmt.Sprintf("row %d: rowH %v vs %v base %v vs %v", i, ki.rowH[i], kf.rowH[i], ki.rowBase[i], kf.rowBase[i])
									break
								}
							}
						}
						t.Fatalf("step %d (%s): fragments differ: %s (%v %v) %s", step, what, d, ki != nil, kf != nil, msg)
					}
					// what the paint found out about the rows, carried across the
					// edit or found afresh, is what a look at every row finds
					for f, info := range inc.cullKids {
						want := searchableKids(f)
						if info.stamp == [4]int{inc.layouts, inc.paintGen, inc.editLayouts, inc.recolLayouts} && (info.ok != want.ok || !slices.Equal(info.keep, want.keep)) {
							t.Fatalf("step %d (%s): the search information of a row group is %+v, a look at every row gives %+v", step, what, info, want)
						}
					}
					fl := NewDisplayList()
					if err := fresh.Paint(fl, PaintOptions{}); err != nil {
						t.Fatal(err)
					}
					if a, b := paintSignature(kept), paintSignature(fl); a != b {
						t.Fatalf("step %d (%s): the list differs from a fresh page's\n%s", step, what, firstDiff(a, b))
					}
				}
				alone += inc.tableRowsAlone
				carried += inc.cullCarried
				if inc.tableRowsAlone == 0 {
					t.Errorf("no layout laid out only the changed rows")
				}
			})
		}
	}
	t.Logf("layouts of changed rows alone: %d, row groups whose search information carried on: %d", alone, carried)
	if carried == 0 {
		t.Errorf("no layout of changed rows handed on the search information of its row groups")
	}
}

// fragDiff finds the first fragment whose box differs from the other tree's
// by more than rounding noise.
func fragDiff(a, b *Fragment, path string) string {
	near := func(x, y float64) bool { return math.Abs(x-y) < 1e-6 }
	if !near(a.X, b.X) || !near(a.Y, b.Y) || !near(a.W, b.W) || !near(a.H, b.H) || a.Kind != b.Kind || len(a.Children) != len(b.Children) {
		return fmt.Sprintf("%s: %v [%v %v %v %v] kids %d vs %v [%v %v %v %v] kids %d", path, a.Kind, a.X, a.Y, a.W, a.H, len(a.Children), b.Kind, b.X, b.Y, b.W, b.H, len(b.Children))
	}
	for i := range a.Children {
		if d := fragDiff(a.Children[i], b.Children[i], fmt.Sprintf("%s/%d", path, i)); d != "" {
			return d
		}
	}
	return ""
}

func keepOf(b *Box) *tblKeep {
	if b.cd().trows != nil {
		return b.cd().trows
	}
	for _, c := range b.Children {
		if k := keepOf(c); k != nil {
			return k
		}
	}
	return nil
}
