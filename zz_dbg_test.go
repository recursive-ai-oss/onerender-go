package onerender

import (
	"fmt"
	"os"
	"testing"
)

func TestZZDbg(t *testing.T) {
	f := os.Getenv("DBG")
	if f == "" {
		t.Skip()
	}
	b, _ := os.ReadFile(f)
	p := newTestPage(t, string(b), 800, 600)
	tr := p.Tree()
	for n := NodeID(1); int(n) < tr.Len(); n++ {
		if tr.Kind(n) != NodeElement {
			continue
		}
		r, ok := p.BoundingClientRect(n)
		cls, _ := tr.Attr(n, "class")
		id, _ := tr.Attr(n, "id")
		if ok {
			fmt.Printf("%d %s#%s.%s %.1f %.1f %.1f %.1f\n", n, tr.Tag(n), id, cls, r.X, r.Y, r.W, r.H)
		}
	}
}
