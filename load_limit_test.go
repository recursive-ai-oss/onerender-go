package onerender

import (
	"errors"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

func loadLimitParse(t testing.TB, src string) *onehtml.Document {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestDocumentOverNodeLimitIsRefused(t *testing.T) {
	p := NewPage(Options{Limits: Limits{MaxTreeNodes: 100}})
	small := loadLimitParse(t, "<!DOCTYPE html><body><p>kept</p>")
	if err := p.LoadDocument(small); err != nil {
		t.Fatal(err)
	}
	root := p.Tree().Root()
	for _, src := range []string{
		"<!DOCTYPE html><body>" + strings.Repeat("<b></b>", 50000),
		"<!DOCTYPE html><body><div><template shadowrootmode=open>" + strings.Repeat("<b></b>", 200) + "</template></div>",
	} {
		big := loadLimitParse(t, src)
		if err := p.LoadDocument(big); !errors.Is(err, ErrLimit) {
			t.Fatalf("LoadDocument = %v, want ErrLimit", err)
		}
		if p.Tree().Root() != root {
			t.Error("a refused load replaced the page")
		}
		// The refusal costs no work that grows with the document.
		if n := testing.AllocsPerRun(5, func() { _ = p.LoadDocument(big) }); n > 20 {
			t.Errorf("a refused load allocates %v times", n)
		}
	}
	if !hasLimitDiag(p) {
		t.Error("no limit-exceeded diagnostic")
	}
	// Comments do not count, and a document at the limit loads.
	fits := loadLimitParse(t, "<!DOCTYPE html><body>"+strings.Repeat("<!--c-->", 500)+strings.Repeat("<b></b>", 97))
	if err := p.LoadDocument(fits); err != nil {
		t.Fatal(err)
	}
}

func hasLimitDiag(p *Page) bool {
	for _, d := range p.DiagnosticReport().Entries {
		if d.Kind == DiagLimitExceeded {
			return true
		}
	}
	return false
}

// Elements alike in a document with ::before, ::after or ::marker rules
// share their styles and those of their generated boxes, so the memory of a
// long list does not grow by several styles an item.
func TestGeneratedBoxStylesAreShared(t *testing.T) {
	p := NewPage(Options{})
	src := "<!DOCTYPE html><style>s::before{content:'a'}s:after{content:'b'}li::marker{color:red}</style><body>" +
		strings.Repeat("<s></s>", 500) + "<ul>" + strings.Repeat("<li></li>", 500) + "</ul>"
	if err := p.LoadDocument(loadLimitParse(t, src)); err != nil {
		t.Fatal(err)
	}
	if p.pseudoBuilds > 60 {
		t.Errorf("%d pseudo-element styles built for 1,000 elements of two kinds", p.pseudoBuilds)
	}
	styles := map[*Style]bool{}
	for i := range p.tree.nodes {
		if st := p.tree.nodes[i].style; st != nil {
			styles[st] = true
		}
	}
	if len(styles) > 60 {
		t.Errorf("%d styles for 1,000 elements of two kinds", len(styles))
	}
}
