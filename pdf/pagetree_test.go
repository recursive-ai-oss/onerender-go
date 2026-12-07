package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
)

// checkPageTree walks the page tree of a finished file with the reader and
// checks ISO 32000-1 section 7.7.3.2 on every node: an intermediate node is
// /Type /Pages with /Kids and a /Count equal to the leaf pages below it, a
// leaf is /Type /Page, and every Kids entry points back through /Parent. It
// returns the number of leaves.
func checkPageTree(t *testing.T, b []byte) int {
	t.Helper()
	d, err := onepdf.OpenBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	root := d.Catalog().Dict("Pages")
	if root == nil {
		t.Fatal("catalog has no /Pages")
	}
	var walk func(n *onepdf.Dict, depth int) int
	walk = func(n *onepdf.Dict, depth int) int {
		if depth > 32 {
			t.Fatal("page tree too deep")
		}
		typ, _ := n.Name("Type")
		switch typ {
		case "Page":
			return 1
		case "Pages":
		default:
			t.Fatalf("page tree node with /Type %q", typ)
		}
		kids := n.Array("Kids")
		if kids == nil {
			t.Fatal("/Pages node without /Kids")
		}
		leaves := 0
		for i := range kids.Len() {
			k, _ := d.Resolve(kids.Get(i)).(*onepdf.Dict)
			if k == nil {
				t.Fatalf("/Kids[%d] is not a dictionary", i)
			}
			{
				if p := k.Dict("Parent"); p == nil || p.Ref() != n.Ref() {
					t.Fatalf("/Kids[%d] has no /Parent pointing at its node", i)
				}
			}
			leaves += walk(k, depth+1)
		}
		count, ok := n.Int("Count")
		if !ok || int(count) != leaves {
			t.Fatalf("/Pages /Count = %d (present %v), want %d leaf pages", count, ok, leaves)
		}
		return leaves
	}
	n := walk(root, 0)
	if d.PageCount() != n {
		t.Fatalf("reader counts %d pages, the tree has %d leaves", d.PageCount(), n)
	}
	return n
}

// dumpPDF keeps a copy of a produced file when ONERENDER_PDF_DUMP names a
// directory, so an external checker can be pointed at what the tests write.
func dumpPDF(t *testing.T, name string, b []byte) {
	t.Helper()
	dir := os.Getenv("ONERENDER_PDF_DUMP")
	if dir == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, name+".pdf"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// The root of the page tree counts its pages, for one page and many; an
// empty file is refused, compressed or not, with and without destinations and bookmarks.
func TestPageTreeCount(t *testing.T) {
	for _, n := range []int{0, 1, 2, 7} {
		for _, unc := range []bool{false, true} {
			t.Run(fmt.Sprintf("pages%d/uncompressed=%v", n, unc), func(t *testing.T) {
				p, l := pageOf(t, `<h1>Title</h1><p>text</p>`, 300, 200)
				w, err := NewWriter(Options{Pixels: p, Uncompressed: unc})
				if err != nil {
					t.Fatal(err)
				}
				for i := 0; i < n; i++ {
					if err := w.AddPage(l, 300, 200); err != nil {
						t.Fatal(err)
					}
				}
				if n > 0 {
					if err := w.AddDestination("top", 0, 10); err != nil {
						t.Fatal(err)
					}
					if err := w.AddBookmark("First", 1, 0, 0); err != nil {
						t.Fatal(err)
					}
					if err := w.AddBookmark("Last", 2, n-1, 20); err != nil {
						t.Fatal(err)
					}
				}
				var out bytes.Buffer
				if n == 0 {
					// A page tree with no pages is refused rather than written.
					if _, err := w.Finish(&out); !errors.Is(err, onerender.ErrInvalidArgument) || out.Len() != 0 {
						t.Fatalf("empty file: err %v, %d bytes written", err, out.Len())
					}
					return
				}
				if _, err := w.Finish(&out); err != nil {
					t.Fatal(err)
				}
				if got := checkPageTree(t, out.Bytes()); got != n {
					t.Fatalf("%d leaf pages, want %d", got, n)
				}
				dumpPDF(t, fmt.Sprintf("writer-%d-unc%v", n, unc), out.Bytes())
			})
		}
	}
}
