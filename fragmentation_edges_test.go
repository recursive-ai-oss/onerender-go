package onerender

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// nestedRowPages are documents of n divs with display:table-row nested in each
// other, alone and beside paragraphs. A block beside the rows makes pagination
// ask what break values apply at their edges.
var nestedRowPages = []struct {
	name string
	src  func(n int) string
}{
	{"unclosed", func(n int) string { return rowsOpen(n) + "x" }},
	{"closed, after", func(n int) string { return rowsClosed(n) + "<p>after</p>" }},
	{"tall inside", func(n int) string { return rowsOpen(n) + rowParagraphs }},
	{"tall before", func(n int) string { return rowParagraphs + rowsOpen(n) + "x" }},
	{"tall after", func(n int) string { return rowsClosed(n) + rowParagraphs }},
	{"tall both", func(n int) string { return rowParagraphs + rowsClosed(n) + rowParagraphs }},
}

var rowParagraphs = strings.Repeat("<p>words on a line</p>", 120)

func rowsOpen(n int) string { return strings.Repeat(`<div style="display:table-row">`, n) }

func rowsClosed(n int) string { return rowsOpen(n) + "x" + strings.Repeat("</div>", n) }

// nestedFlex is n flex containers of the given style, each the first item of
// the one around it and beside a second item: the first item is both a member
// of the first flex line and the first child, like a row's first cell.
func nestedFlex(style string, n int) string {
	return strings.Repeat(`<div style="display:flex;`+style+`">`, n) + "x" + strings.Repeat("<div>y</div></div>", n) + "<p>after</p>"
}

// A row passes on the break values of its cells, and its first cell is also the
// first child that every box looks at: asked naively, each level of nesting
// doubles the work, and 40 levels never finish.
func TestPaginateNestedTableRows(t *testing.T) {
	for _, doctype := range []string{"<!DOCTYPE html>", ""} {
		for _, page := range nestedRowPages {
			for _, n := range []int{10, 24, 40, 200} {
				name := fmt.Sprintf("%s%s, %d levels", doctype, page.name, n)
				paginateInTime(t, name, doctype+"<body>"+page.src(n))
				paginateInTime(t, name+" in columns", doctype+`<body><div style="columns:2">`+page.src(n))
			}
		}
	}
}

// paginateInTime loads, lays out and paginates src, and stops the test when
// that does not end. The limit is far above what the work needs, so that only
// doubled work reaches it.
func paginateInTime(t *testing.T, name, src string) {
	t.Helper()
	fonts := loadTestFonts(t)
	doc := parseHTML(t, src)
	done := make(chan int, 1)
	start := time.Now()
	go func() {
		p := NewPage(Options{Width: 800, Height: 600, Fonts: fonts})
		if err := p.LoadDocument(doc); err != nil {
			done <- 0
			return
		}
		done <- len(p.Paginate(PagedOptions{}).Pages)
	}()
	select {
	case pages := <-done:
		if pages == 0 {
			t.Errorf("%s: no pages", name)
		}
		t.Logf("%s: %d pages in %v", name, pages, time.Since(start))
	case <-time.After(60 * time.Second):
		t.Fatalf("%s: pagination did not finish", name)
	}
}

// The items of a flex line pass their break values on in the same way, on
// screen in columns as much as on pages.
func TestPaginateNestedFlex(t *testing.T) {
	for _, style := range []string{"", "flex-direction:row-reverse", "flex-direction:column;flex-wrap:wrap"} {
		for _, n := range []int{10, 24, 40, 100} {
			src := "<!DOCTYPE html><body>" + nestedFlex(style, n)
			paginateInTime(t, fmt.Sprintf("flex %q, %d levels", style, n), src)
			paginateInTime(t, fmt.Sprintf("flex %q in columns, %d levels", style, n), `<!DOCTYPE html><body><div style="columns:2">`+nestedFlex(style, n))
		}
	}
}

// The answers about box edges are kept, so the boxes looked into grow with the
// strip and not with the number of paths through it.
func TestCollectBreaksLooksOnceAtEachBox(t *testing.T) {
	for _, n := range []int{10, 24, 40, 200} {
		p := newTestPage(t, "<!DOCTYPE html><body>"+nestedRowPages[1].src(n), 800, 600)
		fragments := 0
		for stack := []*Fragment{p.root}; len(stack) > 0; {
			f := stack[len(stack)-1]
			stack = append(stack[:len(stack)-1], f.Children...)
			fragments++
		}
		fr := CollectBreaks(p.root, FragmentPages, p.limits.MaxBoxDepth)
		t.Logf("%d levels: looked into %d boxes, the strip has %d", n, fr.edgeLooks, fragments)
		// Two edges a box; a box on a chain longer than edgeChain is looked
		// into again for each place it can have on it.
		limit := 2 * edgeChain * fragments
		if fr.edgeLooks == 0 || fr.edgeLooks > limit {
			t.Errorf("%d levels: looked into %d boxes, the strip has %d", n, fr.edgeLooks, fragments)
		}
	}
}

// A forced break deep inside nested rows reaches the edge of the outermost one.
func TestNestedTableRowsPassForcedBreak(t *testing.T) {
	src := "<!DOCTYPE html><body><div>before</div>" + rowsOpen(20) + `<div style="break-before:page">x</div>`
	p := newTestPage(t, src, 800, 600)
	if d := p.Paginate(PagedOptions{}); len(d.Pages) != 2 {
		t.Errorf("%d pages, want 2", len(d.Pages))
	}
}
