package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// copyBuilder rebuilds the live tree of src in a fresh builder: what a
// from-scratch layout of the final tree would see.
func copyBuilder(tb testing.TB, src *Builder, opts Options) *Builder {
	tb.Helper()
	dst := NewBuilder(opts)
	root := src.Root()
	if root == (BuildNode{}) {
		return dst
	}
	type pair struct{ s, d BuildNode }
	copyOne := func(parent BuildNode, s BuildNode) BuildNode {
		x := src.get(s)
		var d BuildNode
		var err error
		switch {
		case x.isText:
			d, err = dst.AddText(parent, x.text)
		case parent == (BuildNode{}):
			d, err = dst.AddRoot(x.tag)
		default:
			d, err = dst.AddElement(parent, x.tag)
		}
		if err != nil {
			tb.Fatal(err)
		}
		if x.isText {
			return d
		}
		dst.SetDeclaration(d, x.decl.Clone())
		dst.SetStates(d, x.states)
		for i, sd := range x.stateStyle {
			if sd != nil {
				dst.SetStateStyle(d, NodeStates(1)<<i, *sd)
			}
		}
		dst.SetControl(d, x.ctl)
		if x.hasSpans {
			dst.SetSpans(d, int(x.spanCols), int(x.spanRows))
		}
		return d
	}
	stack := []pair{{root, copyOne(BuildNode{}, root)}}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for c := range src.Children(p.s) {
			stack = append(stack, pair{c, copyOne(p.d, c)})
		}
	}
	return dst
}

// dumpList summarises a display list without the item ids, which depend on
// the order nodes were made in.
func dumpList(p *Page) string {
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		return "error: " + err.Error()
	}
	var sb strings.Builder
	for _, it := range l.Items() {
		fmt.Fprintf(&sb, "%d %.3f %.3f %.3f %.3f %v %v\n", it.Kind, it.Rect.X, it.Rect.Y, it.Rect.W, it.Rect.H, it.Paint.Color, it.Radii)
	}
	return sb.String()
}

type propGen struct {
	r     *rand.Rand
	nodes []BuildNode // every node ever made; stale ones are skipped
}

func (g *propGen) pick(s []string) string { return s[g.r.Intn(len(s))] }

var (
	propTags   = []string{"div", "div", "span", "p", "div", "section"}
	propValues = [][2]string{
		{"display", "block"}, {"display", "inline"}, {"display", "inline-block"}, {"display", "flex"}, {"display", "none"},
		{"width", "40px"}, {"width", "30%"}, {"height", "20px"}, {"margin", "3px"}, {"padding", "2px 5px"},
		{"float", "left"}, {"position", "relative"}, {"position", "absolute"}, {"left", "7px"}, {"top", "4px"},
		{"color", "red"}, {"font-size", "20px"}, {"border", "2px solid blue"}, {"background-color", "#cde"},
		{"line-height", "1.5"}, {"text-align", "center"}, {"flex-grow", "1"}, {"overflow", "hidden"}, {"opacity", "0.5"},
	}
	propControls = []Control{
		{Kind: ControlTextField}, {Kind: ControlTextField, States: ControlDisabled}, {Kind: ControlCheckbox, States: ControlChecked},
		{Kind: ControlRadio}, {Kind: ControlRange, Fraction: 0.3}, {Kind: ControlProgress, Fraction: 0.6}, {Kind: ControlMeter, Fraction: 0.8},
		{Kind: ControlButton}, {Kind: ControlTextarea}, {Kind: ControlSelectMenu}, {Kind: ControlNone},
	}
)

func (g *propGen) live(b *Builder) (BuildNode, bool) {
	for tries := 0; tries < 8 && len(g.nodes) > 0; tries++ {
		n := g.nodes[g.r.Intn(len(g.nodes))]
		if b.Valid(n) {
			return n, true
		}
	}
	return BuildNode{}, false
}

func (g *propGen) element(b *Builder) (BuildNode, bool) {
	for tries := 0; tries < 8; tries++ {
		if n, ok := g.live(b); ok && !b.IsText(n) {
			return n, true
		}
	}
	return BuildNode{}, false
}

// step makes one random edit.
func (g *propGen) step(b *Builder) {
	root := b.Root()
	if root == (BuildNode{}) {
		r, err := b.AddRoot("html")
		if err != nil {
			return
		}
		b.SetProperty(r, "display", "block")
		g.nodes = append(g.nodes, r)
		return
	}
	switch k := g.r.Intn(16); {
	case k < 4 && b.Count() < 40:
		if par, ok := g.element(b); ok {
			var n BuildNode
			var err error
			if g.r.Intn(4) == 0 {
				n, err = b.AddText(par, g.pick([]string{"hello", "a longer run of words to wrap", "x", " "}))
			} else {
				n, err = b.AddElement(par, g.pick(propTags))
			}
			if err == nil {
				g.nodes = append(g.nodes, n)
			}
		}
	case k == 4:
		if n, ok := g.live(b); ok && n != root {
			if par, ok := g.element(b); ok {
				b.Move(n, par, BuildNode{}) // an error (a cycle) changes nothing
			}
		}
	case k == 5:
		if n, ok := g.live(b); ok && n != root && g.r.Intn(2) == 0 {
			b.Remove(n)
		}
	case k == 6:
		if n, ok := g.live(b); ok && b.IsText(n) {
			b.SetText(n, g.pick([]string{"changed", "", "two words", "an even longer replacement text that wraps"}))
		}
	case k < 11:
		if n, ok := g.element(b); ok {
			v := propValues[g.r.Intn(len(propValues))]
			b.SetProperty(n, v[0], v[1])
		}
	case k == 11:
		if n, ok := g.element(b); ok {
			b.EditDeclaration(n, func(d *Declaration) {
				v := propValues[g.r.Intn(len(propValues))]
				d.Set(v[0], v[1])
				d.Remove(propValues[g.r.Intn(len(propValues))][0])
			})
		}
	case k == 12:
		if n, ok := g.element(b); ok {
			var d Declaration
			v := propValues[g.r.Intn(len(propValues))]
			d.Set(v[0], v[1])
			st := NodeStates(1) << g.r.Intn(3)
			b.SetStateStyle(n, st, d)
			b.SetStates(n, NodeStates(g.r.Intn(8)))
		}
	case k == 13:
		if n, ok := g.element(b); ok && n != root {
			c := propControls[g.r.Intn(len(propControls))]
			if tag := b.Tag(n); tag != "input" {
				_ = tag
			}
			b.SetControl(n, c)
		}
	case k == 14:
		if n, ok := g.element(b); ok {
			b.Invalidate(n)
		}
	default:
		if n, ok := g.element(b); ok {
			b.SetSpans(n, 1+g.r.Intn(3), 1+g.r.Intn(2))
		}
	}
}

func runBuilderProperty(t *testing.T, seed int64, steps int) {
	opts := Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)}
	g := &propGen{r: rand.New(rand.NewSource(seed))}
	b := NewBuilder(opts)
	for i := 0; i < steps; i++ {
		for k := 1 + g.r.Intn(3); k > 0; k-- {
			g.step(b)
		}
		if err := b.Flush(); err != nil {
			t.Fatalf("seed %d step %d: Flush: %v", seed, i, err)
		}
		got := dumpGeometry(b.Page())
		gotList := dumpList(b.Page())
		fresh := copyBuilder(t, b, opts)
		if err := fresh.Flush(); err != nil {
			t.Fatalf("seed %d step %d: fresh Flush: %v", seed, i, err)
		}
		if want := dumpGeometry(fresh.Page()); got != want {
			t.Fatalf("seed %d step %d: incremental geometry differs from a fresh build\n%s\n%s", seed, i, firstDiff(got, want), dumpBuilder(b))
		}
		if want := dumpList(fresh.Page()); gotList != want {
			t.Fatalf("seed %d step %d: incremental display list differs from a fresh build\n%s", seed, i, firstDiff(gotList, want))
		}
	}
}

func TestBuilderIncrementalEqualsFull(t *testing.T) {
	seeds, steps := 60, 14
	if !testing.Short() {
		seeds, steps = 400, 20
	}
	for s := 0; s < seeds; s++ {
		runBuilderProperty(t, int64(s), steps)
	}
}

// dumpBuilder lists the live tree: tag, declaration, states, control.
func dumpBuilder(b *Builder) string {
	var sb strings.Builder
	var walk func(n BuildNode, depth int)
	walk = func(n BuildNode, depth int) {
		x := b.get(n)
		sb.WriteString(strings.Repeat(" ", depth))
		if x.isText {
			fmt.Fprintf(&sb, "%q\n", x.text)
		} else {
			fmt.Fprintf(&sb, "<%s> {%s} st=%d ctl=%+v\n", x.tag, x.decl.String(), x.states, x.ctl)
		}
		for c := range b.Children(n) {
			walk(c, depth+1)
		}
	}
	if r := b.Root(); r != (BuildNode{}) {
		walk(r, 0)
	}
	return sb.String()
}
