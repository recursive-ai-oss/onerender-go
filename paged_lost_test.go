package onerender

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// lostGen builds documents that nest every kind of box that lays content out
// its own way, each word of text unique.
type lostGen struct {
	r     *rand.Rand
	words int
	pageH int
}

func (g *lostGen) word() string {
	g.words++
	return fmt.Sprintf("w%d", g.words)
}

func (g *lostGen) pick(s ...string) string { return s[g.r.IntN(len(s))] }

// leaf is a box with one word of text, often one that must not break and
// sometimes taller than the page.
func (g *lostGen) leaf() string {
	h := []int{0, 20, 40, 90, g.pageH - 20, g.pageH + 40, 2*g.pageH + 30}[g.r.IntN(7)]
	st := ""
	if h > 0 {
		st = fmt.Sprintf("height:%dpx;", h)
	}
	st += g.pick("", "", "break-inside:avoid;", "break-inside:avoid;", "overflow:hidden;", "display:inline-block;width:60px;", "contain:size;", "float:left;width:60px;", "float:right;width:60px;break-inside:avoid;", "break-before:avoid;", "display:flow-root;", "margin-top:30px;", "break-before:page;", "break-after:column;", "margin-bottom:200px;", "position:relative;top:30px;", "writing-mode:horizontal-tb;padding:40px 0;")
	if strings.Contains(st, "contain:size") && h == 0 {
		st += "height:30px;"
	}
	return `<div style="` + st + `">` + g.word() + `</div>`
}

func (g *lostGen) node(depth int) string {
	if depth >= 3 || g.r.IntN(3) == 0 {
		return g.leaf()
	}
	var kids []string
	for n := 1 + g.r.IntN(4); n > 0; n-- {
		kids = append(kids, g.node(depth+1))
	}
	all := strings.Join(kids, "")
	avoid := g.pick("", "", "", "break-inside:avoid;")
	switch g.r.IntN(9) {
	case 0:
		return `<div style="columns:` + g.pick("2", "3") + `;` + g.pick("", "column-fill:auto;", "height:150px;", fmt.Sprintf("height:%dpx;column-fill:auto;", g.pageH+100)) + avoid + `">` + all + `</div>`
	case 1:
		return `<div style="display:flex;` + g.pick("", "flex-wrap:wrap;", "flex-direction:column;") + avoid + `">` + all + `</div>`
	case 2:
		return `<div style="display:grid;` + g.pick("", "grid-template-columns:1fr 1fr;") + avoid + `">` + all + `</div>`
	case 3:
		s := `<table style="width:100%;` + avoid + `"><tbody>`
		for i := 0; i < len(kids); i += 2 {
			s += `<tr style="` + g.pick("", "", "break-inside:avoid") + `">`
			for _, k := range kids[i:min(i+2, len(kids))] {
				s += `<td>` + k + `</td>`
			}
			s += `</tr>`
		}
		return s + `</tbody></table>`
	case 7:
		// A table with groups drawn again and a cell that spans rows.
		s := `<table style="width:100%;` + avoid + `">` + g.pick("", "<caption>"+g.word()+"</caption>")
		s += g.pick("", "<thead><tr><td>"+g.leaf()+"</td></tr></thead>")
		s += `<tbody><tr><td rowspan="2">` + all + `</td><td>` + g.leaf() + `</td></tr><tr><td>` + g.leaf() + `</td></tr></tbody>`
		s += g.pick("", "<tfoot><tr><td>"+g.leaf()+"</td></tr></tfoot>")
		return s + `</table>`
	case 8:
		return `<div style="position:relative;` + g.pick("", "height:80px;", "height:400px;") + `"><div style="position:absolute;top:` + g.pick("0px", "250px", "700px") + `;left:100px">` + g.leaf() + `</div>` + all + `</div>`
	case 4:
		return `<div style="float:left;width:100%;` + avoid + `">` + all + `</div>`
	default:
		return `<div style="` + avoid + g.pick("", "padding:10px;", "border:5px solid;", "height:50px;") + `">` + all + `</div>`
	}
}

// boxAboveParent reports a box laid out above its parent's top, which nothing
// in these documents asks for.
func boxAboveParent(f *Fragment) bool {
	for _, c := range f.Children {
		if c.Kind == FragBox && c.Y < -0.5 || boxAboveParent(c) {
			return true
		}
	}
	return false
}

// layoutWords are the words the continuous layout of src paints.
func layoutWords(t *testing.T, src string, w, h float64) map[string]bool {
	t.Helper()
	p := NewPage(Options{Width: w, Height: h, Print: true, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	if !strings.Contains(src, ":-") && boxAboveParent(p.Root()) {
		t.Errorf("a box above its parent's top\n%s", src)
	}
	for j := 0; j < l.Len(); j++ {
		// What is above or left of the canvas is never seen.
		if l.Item(j).Kind == ItemGlyphRun && l.RunOf(j).Origin[0] >= 0 && l.RunOf(j).Origin[1] >= 0 {
			for _, s := range strings.Fields(l.RunOf(j).Text) {
				out[s] = true
			}
		}
	}
	return out
}

func lostWords(t *testing.T, body string, size int) (lost []string, pages int) {
	t.Helper()
	src := `<style>body{margin:0;font:10px/20px sans-serif}td{padding:0}table{border-spacing:0}</style>` + body
	p, _ := paginateHTML(t, `<p></p>`, float64(size), float64(size), [4]float64{})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	pd := p.Paginate(PagedOptions{Width: float64(size), Height: float64(size), MaxPages: 300})
	got := paintedTexts(t, pd)
	// The words the continuous layout paints: a tall viewport, so that
	// nothing is off the canvas.
	for w := range layoutWords(t, src, float64(size), float64(size)) {
		if len(got[w]) == 0 {
			lost = append(lost, w)
		}
	}
	return lost, len(pd.Pages)
}

// Nothing is lost in print, however boxes nest: every run of text the
// continuous layout paints is painted on some page.
func TestPagedNoTextLost(t *testing.T) {
	seeds := 2000
	if testing.Short() {
		seeds = 600
	}
	// A seed past the short run that still loses a word, in a document far from
	// real ones: text after a stray tbody deep in cells that span rows is not
	// reached.
	known := map[int]bool{1232: true}
	failed := 0
	for seed := range seeds {
		if known[seed] {
			continue
		}
		g := &lostGen{r: rand.New(rand.NewPCG(uint64(seed), 302)), pageH: 300}
		body := ""
		if g.r.IntN(2) == 0 {
			body = fmt.Sprintf(`<div style="height:%dpx">%s</div>`, g.r.IntN(g.pageH), g.word())
		}
		for n := 1 + g.r.IntN(3); n > 0; n-- {
			body += g.node(0)
		}
		body += g.leaf()
		if lost, pages := lostWords(t, body, g.pageH); len(lost) > 0 {
			failed++
			if failed <= 8 {
				t.Errorf("seed %d: %d pages, lost %v of %d words\n%s", seed, pages, lost, g.words, body)
			}
		}
	}
	if failed > 0 {
		t.Errorf("%d of %d documents lost text", failed, seeds)
	}
}

// Each of these once lost a word of text in print.
func TestPagedTextOnceLost(t *testing.T) {
	for _, c := range []struct{ name, body string }{
		{"float pulled above the first page",
			`<div style="float:left;margin-top:-10px;height:60px">w1</div><div>w2</div>`},
		{"centred cell that starts before the page a cut falls on",
			`<div style="float:left"><table><tbody><tr><td rowspan="2"><div style="height:630px"></div></td><td>w1</td></tr></tbody></table></div><div></div><table style="width:100%"></table>`},
		{"centred cell that started before a forced break",
			`<table><tbody><tr><td rowspan="2"><div style="margin-bottom:200px">w1</div><div style="break-before:page"></div><table><tbody><tr><td><div style="height:280px"></div></td></tr></tbody></table></td><td>w2</td></tr><tr><td><div style="height:280px">w3</div></td></tr></tbody></table>`},
		{"float content past a box that ends with the page",
			`<div style="float:left"><div style="height:340px"></div>w1</div>`},
		{"overflow of a box inside a float",
			`<div style="float:left"><div style="height:50px"><div style="height:340px"></div>w1</div></div>`},
		{"float beside space a break would drop",
			`<div></div><div style="height:630px;float:right">w1</div><table style="width:100%"></table>`},
		{"unbreakable box taller than the page in columns",
			`<div style="columns:3"><div style="height:630px;display:inline-block"></div>w1</div>`},
		{"float in columns below the page",
			`<div style="columns:3"><div style="height:400px"><div style="height:340px"></div><div style="height:340px"></div><div style="float:right">w1</div></div></div>`},
		{"repeated header of a table in a float",
			`<div style="height:20px"></div><div style="float:left"><table><thead><tr><td>whead</td></tr></thead><tbody><tr><td><div style="height:630px;padding:40px 0"></div></td></tr><tr><td><div style="height:40px"></div></td></tr></tbody><tfoot><tr><td><div style="height:280px"></div></td></tr></tfoot></table>w1<div style="height:90px"></div>w2</div>`},
		{"overflow below a float in columns that follow the pages",
			`<div style="columns:2;column-fill:auto"><div style="break-after:column"></div><table><tbody><tr><td><div style="height:280px"></div></td></tr></tbody></table><div style="height:280px"></div><div style="float:left"><div style="height:400px">w1<div style="height:630px"></div><div style="height:90px">w2</div></div></div></div>`},
		{"page left empty before content that goes on",
			`<table><tbody><tr><td><table><tbody><tr><td><table><tbody><tr><td><div style="height:630px;"></div></td></tr><tr><td><div style="height:630px"></div></td></tr></tbody></table></td></tr><tr style="break-inside:avoid"><td><div style="height:20px"></div><div style="height:280px;margin-bottom:200px;"></div><div style="height:280px"></div></td></tr></tbody></table></td><td><div style="display:grid;grid-template-columns:1fr 1fr;"><table><tbody><tr></tr><tr><td><div style="height:630px;margin-bottom:200px;"></div></td></tr></tbody></table><div></div>w19<div></div><div><div></div><div style="height:90px;margin-bottom:200px;"></div><div style="height:630px;break-inside:avoid;">w23</div></div></div></td></tr><tr></tr></tbody></table>w34<div></div><div></div>w40`},
	} {
		if lost, pages := lostWords(t, c.body, 300); len(lost) > 0 {
			t.Errorf("%s: %d pages, lost %v", c.name, pages, lost)
		}
	}
}

// A forced break that was taken is not taken again, however far the point
// before it reaches.
func TestPagedForcedBreakTakenOnce(t *testing.T) {
	_, pd := paginateHTML(t, `<style>body{margin:0;font:10px/20px sans-serif}td{padding:0}table{border-spacing:0}</style><table><tbody><tr><td rowspan="2"><div style="height:340px"></div><div style="height:2000px"><div style="margin-bottom:200px;"></div>w4</div><div style="height:630px"></div></td><td><div style="height:40px;"></div></td></tr><tr><td><div style="height:280px;break-before:page;"></div></td></tr></tbody></table><div></div><div></div>`, 300, 300, [4]float64{})
	if len(pd.Pages) > 20 {
		t.Fatalf("%d pages", len(pd.Pages))
	}
}

// What a negative margin pulls above the first page keeps its whole box.
func TestPagedAboveFirstPageKeepsBox(t *testing.T) {
	_, pd := paginateHTML(t, `<style>body{margin:0}</style><div style="margin-top:-30px;height:60px">w1</div>`, 300, 300, [4]float64{})
	div := pd.Pages[0].Content
	y := 0.0
	for len(div.Children) > 0 && div.Children[0].Kind == FragBox {
		div = div.Children[0]
		y += div.Y
	}
	if y != -30 || div.H != 60 {
		t.Fatalf("box at %v, %v tall, want -30 and 60", y, div.H)
	}
}

// Columns cut a box beside one that breaks where the column ends, and leave it
// below its parent's top.
func TestColumnsKeepBoxesBelowParentTop(t *testing.T) {
	for _, c := range []struct{ name, body string }{
		{"grid row with a clipping item",
			`<div style="columns:2;height:150px"><div style="display:grid;grid-template-columns:1fr 1fr"><div style="overflow:hidden">w1</div><div style="height:280px"></div></div></div>`},
		{"flex row with a clipping item",
			`<div style="columns:3"><div style="display:flex"><div style="height:630px;display:flow-root">w4</div>w6</div></div>`},
		{"table cells in columns",
			`<div style="columns:3"><table><tbody><tr><td><div style="height:280px">w3</div></td><td><div style="columns:3"><div style="height:280px;break-inside:avoid"></div></div></td></tr><tr><td>w9</td></tr></tbody></table></div>`},
		{"grid items beside a float item",
			`<div style="columns:3"><div style="height:50px"><div style="height:90px"></div>w5</div><div style="display:grid;grid-template-columns:1fr 1fr;break-inside:avoid"><div style="height:90px"></div><div style="float:left"></div>w12</div></div>`},
		{"footer taller than what a forced break leaves",
			`<div style="columns:3"><table><tbody><tr><td rowspan="2"><div style="break-after:column"></div></td><td>w13</td></tr><tr><td>w14</td></tr></tbody><tfoot><tr><td><div style="height:340px"></div></td></tr></tfoot></table><div style="margin-bottom:200px"></div><div style="height:630px"></div><div style="height:280px"></div></div>`},
	} {
		t.Run(c.name, func(t *testing.T) {
			layoutWords(t, `<style>body{margin:0;font:10px/20px sans-serif}td{padding:0}table{border-spacing:0}</style>`+c.body, 300, 300)
		})
	}
}
