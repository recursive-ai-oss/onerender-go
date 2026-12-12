package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// paintSignature lists what a list draws without the ids and node handles
// that differ between two pages of one document.
func paintSignature(l *DisplayList) string {
	var sb strings.Builder
	for i := range l.items {
		it := &l.items[i]
		if it.Kind.IsPop() || it.Kind == ItemBeginTag || it.Kind == ItemEndTag {
			continue
		}
		fmt.Fprintf(&sb, "%v %v %v %v", it.Kind, it.Local, it.Root, it.Paint)
		switch it.Kind {
		case ItemGlyphRun:
			r := l.RunOf(i)
			_, x, y, _ := l.GlyphsOf(i)
			fmt.Fprintf(&sb, " %q %v %v %v %v", r.Text, r.Origin, r.Size, x, y)
		case ItemBorder:
			fmt.Fprintf(&sb, " %+v", *l.BorderOf(i))
		case ItemFillPath, ItemPushClipPath:
			fmt.Fprintf(&sb, " %+v", l.PathOf(i))
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

func listDoc(rows []string, attrs string) string {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0"><style>li{margin:2px 0}li.sq{list-style:square}li.hid{display:none}li.in{list-style-position:inside}li.big{font-size:22px}li.c{counter-increment:foo 3}</style>`)
	fmt.Fprintf(&sb, `<ol id=o %s>`, attrs)
	for _, r := range rows {
		sb.WriteString(r)
	}
	sb.WriteString(`</ol><p>after</p>`)
	return sb.String()
}

// Rows of a list that come, go, move or change style leave the list a fresh
// page makes: markers follow the numbering (CSS Lists 3), the geometry is a
// fresh page's, and the retained display list patched in place draws what a
// fresh paint of the page draws.
func TestListRowEditsEqualFresh(t *testing.T) {
	seeds := 12
	if testing.Short() {
		seeds = 3
	}
	classes := []string{"", "", "sq", "hid", "in", "big", "c"}
	for _, dpr := range []float64{1, 2} {
		for seed := int64(1); seed <= int64(seeds); seed++ {
			t.Run(fmt.Sprintf("dpr%v/%d", dpr, seed), func(t *testing.T) {
				rnd := rand.New(rand.NewSource(seed))
				mk := func() string {
					cl := classes[rnd.Intn(len(classes))]
					v := ""
					if rnd.Intn(8) == 0 {
						v = fmt.Sprintf(` value=%d`, rnd.Intn(20))
					}
					return fmt.Sprintf(`<li class="%s"%s>item %d</li>`, cl, v, rnd.Intn(1000))
				}
				var rows []string
				for range 30 + rnd.Intn(40) {
					rows = append(rows, mk())
				}
				doc := parseHTML(t, listDoc(rows, ""))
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
					ol := doc.ElementByID("o")
					var lis []onehtml.Node
					for c := ol.FirstChild(); c.Valid(); c = c.NextSibling() {
						if c.Kind() == onehtml.ElementNode {
							lis = append(lis, c)
						}
					}
					ed := doc.Edit()
					what := ""
					for range 1 + rnd.Intn(3) {
						if len(lis) == 0 {
							_ = ed.AppendHTML(ol, mk())
							continue
						}
						li := lis[rnd.Intn(len(lis))]
						switch k := rnd.Intn(6); k {
						case 0, 1:
							_ = ed.InsertHTMLBefore(li, mk())
							what += " insert"
						case 2:
							_ = ed.Remove(li)
							what += " remove"
						case 3: // move: take it out and put it before another
							other := lis[rnd.Intn(len(lis))]
							if other != li {
								html := li.OuterHTML()
								_ = ed.Remove(li)
								_ = ed.InsertHTMLBefore(other, html)
								what += " move"
							}
						case 4:
							_ = ed.SetAttribute(li, "class", classes[rnd.Intn(len(classes))])
							what += " class"
						default:
							_ = ed.SetAttribute(li, "value", fmt.Sprint(rnd.Intn(30)))
							what += " value"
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
				}
			})
		}
	}
}
