package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// pagesDigest paints every page of a paginated document into one string.
func pagesDigest(tb testing.TB, html string) string {
	tb.Helper()
	_, d := paginate(tb, html, PagedOptions{})
	var sb strings.Builder
	fmt.Fprintf(&sb, "pages %d\n", len(d.Pages))
	for i := range d.Pages {
		l := NewDisplayList()
		if err := d.PaintPage(l, i, PaintOptions{}); err != nil {
			tb.Fatal(err)
		}
		fmt.Fprintf(&sb, "page %d\n", i)
		for _, it := range l.Items() {
			fmt.Fprintf(&sb, "%d %.3f %.3f %.3f %.3f %v\n", it.Kind, it.Rect.X, it.Rect.Y, it.Rect.W, it.Rect.H, it.Paint.Color)
		}
	}
	return sb.String()
}

// Slicing a long child list through its index gives the pieces the plain scan
// does, for boxes that end above a page, hang out of one, float, are
// positioned, and break on their own.
func TestSliceChildIndexMatchesScan(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(pagedHead + `}div{margin:0}</style><body>`)
	for i := 0; i < 300; i++ {
		switch i % 7 {
		case 0:
			sb.WriteString(`<div style="height:23px;background:#f00"></div>`)
		case 1:
			sb.WriteString(`<div style="height:10px;position:relative"><div style="position:absolute;top:150px;height:20px;width:30px;background:#0a0"></div></div>`)
		case 2:
			sb.WriteString(`<div style="float:left;width:20px;height:30px;background:#00f"></div>`)
		case 3:
			sb.WriteString(`<div style="break-after:page;height:5px;background:#ff0"></div>`)
		case 4:
			sb.WriteString(`<div style="height:0"></div>`)
		case 5:
			sb.WriteString(`<p>line ` + fmt.Sprint(i) + `</p>`)
		default:
			sb.WriteString(`<div style="height:90px;background:#0ff"></div>`)
		}
	}
	html := sb.String()
	with := pagesDigest(t, html)
	old := childIndexMin
	childIndexMin = 1 << 30
	defer func() { childIndexMin = old }()
	without := pagesDigest(t, html)
	if with != without {
		t.Fatalf("indexed slicing differs from the plain scan:\n%.400s\n---\n%.400s", with, without)
	}
	if !strings.Contains(with, "page 20") {
		t.Fatalf("the document should span many pages:\n%.200s", with)
	}
}
