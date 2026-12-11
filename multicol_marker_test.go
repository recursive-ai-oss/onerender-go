package onerender

import "testing"

// The marker of a list item follows the item's first line into the column
// that line is in, not the one the item's box starts in.
func TestMulticolMarkerFollowsFirstLine(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`#li{display:list-item}</style><div style="font-size:20px;line-height:50px;columns:2;column-fill:auto;width:200px;height:100px">`+
		`<div style="height:80px">Normal</div><div id=li><div style="height:10px"></div><div>List item</div></div></div>`, 600, 600)
	cols := fragmentsOf(p, FragColumn)
	if len(cols) != 2 {
		t.Fatalf("%d columns, want 2", len(cols))
	}
	if n := markerPieces(cols[0]); n != 0 {
		t.Errorf("first column holds %d marker pieces, want 0", n)
	}
	if n := markerPieces(cols[1]); n != 1 {
		t.Errorf("second column holds %d marker pieces, want 1", n)
	}
}

func fragmentsOf(p *Page, k FragmentKind) []*Fragment {
	var out []*Fragment
	var walk func(f *Fragment)
	walk = func(f *Fragment) {
		if f.Kind == k {
			out = append(out, f)
			return
		}
		for _, c := range f.Children {
			walk(c)
		}
	}
	walk(p.Root())
	return out
}

func markerPieces(f *Fragment) int {
	n := 0
	if f.parent != nil && f.parent.Box != nil && f.Box != nil && f.parent.Box.cd().marker == f.Box {
		n++
	}
	for _, c := range f.Children {
		n += markerPieces(c)
	}
	return n
}
