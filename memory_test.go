package onerender

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func tableDoc(rows int, extra string) string {
	var b strings.Builder
	b.WriteString(`<style>td{padding:2px 6px;border:1px solid #888}</style>` + extra + `<table id=t><tbody>`)
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&b, "<tr><td>%d<td>Row %d<td>x", i, i)
	}
	b.WriteString("</tbody></table>")
	return b.String()
}

func hasInvalid(p *Page) bool {
	for _, d := range p.Diagnostics() {
		if d.Kind == DiagInvalidValue {
			return true
		}
	}
	return false
}

// Declarations that are invalid at computed-value time are still reported
// wherever a var() can appear, and a document with none pays nothing for it.
func TestInvalidDeclarationDiagnosticsFollowSubstitution(t *testing.T) {
	for name, tc := range map[string]struct {
		html string
		want bool
	}{
		"none":     {`<p style="color:red">x</p>`, false},
		"inline":   {`<p style="width:var(--missing)">x</p>`, true},
		"sheet":    {`<style>p{width:var(--nope)}</style><p>x</p>`, true},
		"media":    {`<style>@media screen{p{width:VAR(--nope)}}</style><p>x</p>`, true},
		"property": {`<style>@property --a{syntax:"<length>";inherits:false;initial-value:0px}p{--a:red;width:var(--a)}</style><p>x</p>`, true},
	} {
		p := newTestPage(t, tc.html, 400, 300)
		if got := hasInvalid(p); got != tc.want {
			t.Errorf("%s: invalid-value diagnostic %v, want %v", name, got, tc.want)
		}
		if name == "none" && p.invDep {
			t.Error("a document without substitutions is marked")
		}
	}
	// An edit that adds the first var() turns the check on.
	p := newTestPage(t, `<p id=a>x</p>`, 400, 300)
	if p.invDep {
		t.Fatal("a plain document is marked")
	}
	ed := p.doc.Edit()
	if err := ed.SetAttribute(p.DOMNode(byID(t, p, "a")), "style", "width:var(--gone)"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	if !hasInvalid(p) {
		t.Error("an edit that added an invalid var() was not reported")
	}
}

// Elements that agree on tag, class, attributes and parent style share one
// Style, and an attribute that changes the style splits them.
func TestFinalStylesAreShared(t *testing.T) {
	p := newTestPage(t, tableDoc(500, "")+`<table id=u cellpadding=9><tr><td>a<td>b</table>`, 600, 400)
	tr := p.Tree()
	seen := map[*Style]bool{}
	cells := 0
	for n := NodeID(1); int(n) < tr.Len(); n++ {
		if tr.Kind(n) == NodeElement && tr.Tag(n) == "td" {
			cells++
			seen[tr.Style(n)] = true
		}
	}
	if cells != 1502 {
		t.Fatalf("%d cells", cells)
	}
	if len(seen) > 8 { // a few looks, not one per cell
		t.Errorf("%d distinct styles for %d cells", len(seen), cells)
	}
	u := byID(t, p, "u")
	cell := tr.FirstChild(tr.FirstChild(tr.FirstChild(u)))
	if got := tr.Style(cell).Padding[EdgeLeft]; got != PxLength(9) && got != PxLength(6) {
		t.Errorf("padding %v", got)
	}
}

// A page that released its layout lays out again to the same boxes, and the
// paged document it made before still paints the same pages.
func TestReleaseLayout(t *testing.T) {
	p := newTestPage(t, tableDoc(400, ""), 600, 400)
	pd := p.Paginate(PagedOptions{Width: 600, Height: 400, Margin: [4]float64{20, 20, 20, 20}})
	paint := func() [][]Item {
		var out [][]Item
		l := NewDisplayList()
		for i := range pd.Pages {
			if err := pd.PaintPage(l, i, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
			out = append(out, append([]Item(nil), l.Items()...))
		}
		return out
	}
	before := paint()
	p.ReleaseLayout()
	if after := paint(); !reflect.DeepEqual(before, after) {
		t.Error("pages paint differently after the layout was released")
	}
	p.ReleaseLayout() // twice is harmless
	fresh := newTestPage(t, tableDoc(400, ""), 600, 400)
	a, b := p.Root(), fresh.Root()
	if a.W != b.W || a.H != b.H || len(a.Children) != len(b.Children) {
		t.Errorf("laid out again: %vx%v with %d children, fresh %vx%v with %d", a.W, a.H, len(a.Children), b.W, b.H, len(b.Children))
	}
}

// Loading a long table keeps the typed styles of its cells to a handful:
// the live heap after a load stays far below what a style per element costs.
// The bound is on live memory after a collection, not on allocation.
func TestLoadedLongTableStaysSmall(t *testing.T) {
	if testing.Short() {
		t.Skip("allocates a large document")
	}
	doc := parseHTML(t, tableDoc(10000, ""))
	runtime.GC()
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&m1)
	runtime.KeepAlive(p)
	elems := 30000 + 10000
	perElem := float64(int64(m1.HeapAlloc)-int64(m0.HeapAlloc)) / float64(elems)
	// A Style alone is over 3 KB; a shared one leaves the styled node, the
	// DOM node and bookkeeping, well under 1 KB per element.
	if perElem > 1200 {
		t.Errorf("%.0f bytes of live heap per element after load", perElem)
	}
}
