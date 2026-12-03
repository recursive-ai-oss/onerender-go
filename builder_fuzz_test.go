package onerender

import (
	"strings"
	"testing"
)

var (
	fuzzProps = [][2]string{
		{"display", "flex"}, {"display", "grid"}, {"display", "inline-block"}, {"display", "table"}, {"display", "table-cell"},
		{"display", "none"}, {"width", "50%"}, {"height", "1e9px"}, {"margin", "-5px"}, {"position", "absolute"},
		{"float", "right"}, {"columns", "3"}, {"transform", "rotate(3deg)"}, {"font-size", "0"}, {"overflow", "scroll"},
		{"padding", "calc(1px + 2%)"}, {"border", "3px dashed red"}, {"width", "bogus"},
	}
	fuzzTags = []string{"div", "span", "table", "tr", "td", "p", "img", "input", "select", "option", "textarea", "fieldset", "legend"}
)

// FuzzBuilder drives a builder with an arbitrary byte string: each byte (with
// the next as its argument) picks an edit. The builder must not panic, its
// limits must hold, and the same bytes must give the same page.
func FuzzBuilder(f *testing.F) {
	f.Add("\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b")
	f.Add(strings.Repeat("\x00\x00", 300))
	f.Add("\x00\x01\x00\x01\x0c\x03\x0c\x07\x0d\x02\x0e\x00\x04\x01\x05\x00")
	f.Add("\x0c\x00\x0c\x01\x0c\x02\x0c\x03\x0c\x04\x0c\x05\x0c\x06\x0c\x07\x0c\x08\x0c\x09")
	f.Fuzz(func(t *testing.T, cmds string) {
		if a, c := playBuilder(t, cmds), playBuilder(t, cmds); a != c {
			t.Fatalf("the same edits gave different pages\n%s", firstDiff(a, c))
		}
	})
}

// playBuilder runs the edits the bytes name and returns the page's geometry
// and display list.
func playBuilder(t testing.TB, cmds string) string {
	b := NewBuilder(Options{Width: 300, Height: 200, Limits: Limits{MaxTreeNodes: 400, MaxTreeDepth: 40}})
	root, err := b.AddRoot("html")
	if err != nil {
		t.Fatal(err)
	}
	b.SetProperty(root, "display", "block")
	nodes := []BuildNode{root}
	pick := func(c byte) BuildNode {
		n := nodes[int(c)%len(nodes)]
		if !b.Valid(n) {
			return root
		}
		return n
	}
	if len(cmds) > 400 {
		cmds = cmds[:400]
	}
	for i := 0; i+1 < len(cmds); i += 2 {
		op, a := cmds[i]%16, cmds[i+1]
		n := pick(a)
		switch op {
		case 0, 1, 2:
			if c, err := b.AddElement(n, fuzzTags[int(a)%len(fuzzTags)]); err == nil {
				nodes = append(nodes, c)
			}
		case 3:
			if c, err := b.AddText(n, strings.Repeat("ab ", int(a)%9)); err == nil {
				nodes = append(nodes, c)
			}
		case 4:
			_ = b.Move(n, pick(a>>1), BuildNode{})
		case 5:
			if n != root {
				_ = b.Remove(n)
			}
		case 6:
			_ = b.SetText(n, strings.Repeat("z ", int(a)%7))
		case 7, 8:
			p := fuzzProps[int(a)%len(fuzzProps)]
			b.SetProperty(n, p[0], p[1])
		case 9:
			b.SetControl(n, Control{Kind: ControlKind(a % 18), States: ControlStates(a), Fraction: float64(a) / 100})
		case 10:
			b.SetSpans(n, int(a%5)-1, int(a%3))
		case 11:
			b.SetStates(n, NodeStates(a))
		case 12:
			if _, err := b.Flush(); err != nil {
				t.Fatalf("Flush: %v", err)
			}
		case 13:
			var d Declaration
			p := fuzzProps[int(a)%len(fuzzProps)]
			d.Set(p[0], p[1])
			b.SetStateStyle(n, NodeStates(1)<<(a%3), d)
		case 14:
			b.SetNaturalSize(n, float64(a), float64(a%7))
		default:
			b.EditDeclaration(n, func(*Declaration) {})
		}
	}
	if _, err := b.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if b.Count() > 400 {
		t.Fatalf("tree holds %d nodes, limit 400", b.Count())
	}
	return dumpGeometry(b.Page()) + dumpList(b.Page())
}
