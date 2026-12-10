package accessibility_test

import (
	"fmt"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/accessibility"
)

const liveDoc = `<body>
<div id=a aria-live=assertive aria-atomic=true aria-relevant="all"><p id=in>x</p></div>
<div id=b role=status><span id=bin>y</span></div>
<div id=c aria-live=polite><div id=off aria-live=off><i id=offin>z</i></div></div>
<div id=d aria-live=polite aria-busy=true>w</div>
<p id=plain>no region</p>`

// liveFacts loads src into a page and returns its facts and a lookup by id.
func liveFacts(t *testing.T, src string) func(id string) accessibility.Node {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	f, err := accessibility.FromPage(p, accessibility.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return func(id string) accessibility.Node { return liveNode(t, p, f, id) }
}

func liveNode(t *testing.T, p *onerender.Page, f *accessibility.Facts, id string) accessibility.Node {
	t.Helper()
	for _, n := range f.Nodes {
		if v, _ := p.Tree().Attr(n.ID, "id"); n.Kind == accessibility.KindElement && v == id {
			return n
		}
	}
	t.Fatalf("no element %q", id)
	return accessibility.Node{}
}

// Live regions follow WAI-ARIA 1.2 section 6.6.3: aria-live or the role's
// implicit setting makes a region, its descendants share the region's
// settings, aria-live=off ends it, and aria-busy is inherited.
func TestLiveRegionFacts(t *testing.T) {
	node := liveFacts(t, liveDoc)
	a, in := node("a"), node("in")
	if a.Live != "assertive" || !a.LiveRoot || !a.LiveAtomic || a.LiveRelevant != "all" {
		t.Errorf("region root = %+v", a)
	}
	if in.Live != "assertive" || in.LiveRoot || !in.LiveAtomic || in.LiveRelevant != "all" {
		t.Errorf("inside the region = %+v", in)
	}
	if b := node("bin"); b.Live != "polite" || !b.LiveAtomic || b.LiveRelevant != "additions text" {
		t.Errorf("status role region child = %+v", b)
	}
	if o := node("offin"); o.Live != "" {
		t.Errorf("under aria-live=off: %+v", o)
	}
	if d := node("d"); !d.Busy || d.Live != "polite" {
		t.Errorf("busy region = %+v", d)
	}
	if p := node("plain"); p.Live != "" || p.Busy {
		t.Errorf("outside a region: %+v", p)
	}
}

// A page with nothing live reports no live facts.
func TestNoLiveRegions(t *testing.T) {
	if n := liveFacts(t, `<p id=a>x</p>`)("a"); n.Live != "" || n.Busy {
		t.Errorf("%+v", n)
	}
}

// A status message is a live region; its descendants announce with it.
func ExampleNode_live() {
	f, _ := accessibility.FromHTML(`<div id=s role=status aria-busy=true><b id=m>Saved</b></div>`, "", accessibility.Options{})
	for _, n := range f.Nodes {
		if n.Kind == accessibility.KindElement && n.Live != "" {
			fmt.Println(n.Tag, n.Live, n.LiveRoot, n.LiveAtomic, n.LiveRelevant, n.Busy)
		}
	}
	// Output:
	// div polite true true additions text true
	// b polite false true additions text true
}
