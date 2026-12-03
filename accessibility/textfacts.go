package accessibility

import (
	"image/color"
	"math"
	"strings"

	"recursiveai.org/go/onerender"
)

// textFacts fills text boxes, generated text, the colour behind text, text
// opacity and form state.
func (b *builder) textFacts() {
	items := b.l.Items()
	// the first glyph run painted for each text node
	firstRun := map[onerender.NodeID]int{}
	for k := range items {
		if items[k].Kind == onerender.ItemGlyphRun {
			if _, ok := firstRun[items[k].Node]; !ok {
				firstRun[items[k].Node] = k
			}
		}
	}
	elemKids := make([]bool, len(b.nodes))
	for i := range b.nodes {
		n := &b.nodes[i]
		if n.Kind == KindElement && n.Parent >= 0 {
			elemKids[n.Parent] = true
		}
	}
	// the first text node of each element that has painted non-blank text
	textOf := make([]int, len(b.nodes))
	selCount := map[int]int{}
	for i := range b.nodes {
		n := &b.nodes[i]
		textOf[i] = -1
		switch n.Kind {
		case KindText:
			n.TextBoxes = b.p.TextBoxes(n.ID)
			// generated text belongs to the pseudo-element around it
			for a, hops := n.Parent, 0; a >= 0 && hops < 8; a, hops = b.nodes[a].Parent, hops+1 {
				if b.nodes[a].Kind == KindPseudo {
					b.nodes[a].Text += b.t.Text(n.ID)
					break
				}
			}
		case KindElement:
			b.formState(i, n, selCount)
		}
	}
	for i := range b.nodes {
		n := &b.nodes[i]
		if n.Kind != KindText || len(n.TextBoxes) == 0 || n.Parent < 0 {
			continue
		}
		a := n.Parent
		if b.nodes[a].Kind != KindElement || elemKids[a] || textOf[a] >= 0 || strings.TrimSpace(n.Text) == "" {
			continue
		}
		if _, ok := firstRun[n.ID]; ok {
			textOf[a] = i
		}
	}
	for a, ti := range textOf {
		if ti < 0 {
			continue
		}
		n := &b.nodes[a]
		tn := &b.nodes[ti]
		run := firstRun[tn.ID]
		n.HasText = true
		n.TextOpacity = textOpacity(items, run)
		r := tn.TextBoxes[0].Rect
		n.Background, n.HasBackground = b.backgroundBehind(items, run, r.X+r.W/2, r.Y+r.H/2)
	}
}

// textOpacity is the product of the opacities of the groups enclosing item
// k, as a 32-bit float.
func textOpacity(items []onerender.Item, k int) float32 {
	var o float32 = 1
	for s, hops := int(items[k].Parent), 0; s >= 0 && hops <= onerender.ListMaxScopeDepth+1; s, hops = int(items[s].Parent), hops+1 {
		if items[s].Kind == onerender.ItemPushGroup {
			o *= float32(items[s].Opacity)
		}
	}
	return o
}

type layerColor struct {
	r, g, b float64
	a       int // alpha in 1/255
}

// backgroundBehind finds the colour behind the text of the glyph run at item
// t, at the point (x, y). It scans back through the display list for fills
// that cover the point, nearest first, until one is opaque, then composites
// them over white. A fill is faded by every group that encloses it,
// including the groups that enclose the text, as a browser's blended
// background colour is. The colour is absent when an image, inline SVG or
// backdrop filter covers the point first, when a fill sits inside a closed
// filter, mask or non-normal blend scope (those change pixels in ways one
// colour cannot express), or when the scan limit is reached.
func (b *builder) backgroundBehind(items []onerender.Item, t int, x, y float64) (color.NRGBA, bool) {
	var stack []layerColor
	limit := b.o.BackgroundScanLimit
scan:
	for j, steps := t-1, 0; j >= 0; j, steps = j-1, steps+1 {
		if steps >= limit {
			return color.NRGBA{}, false
		}
		it := &items[j]
		var c onerender.Color
		switch it.Kind {
		case onerender.ItemFillRect, onerender.ItemFillRoundedRect, onerender.ItemFillPath:
			if b.t.Kind(it.Node) == onerender.NodeText {
				continue // decorations and shadows of text, not a background
			}
		case onerender.ItemImage, onerender.ItemSVG, onerender.ItemBackdropFilter:
			if covers(it.Root, x, y) {
				return color.NRGBA{}, false
			}
			continue
		default:
			continue
		}
		if !covers(it.Root, x, y) {
			continue
		}
		switch it.Paint.Kind {
		case onerender.PaintSolid:
			c = it.Paint.Color
		default:
			_, stops := b.l.GradientOf(it.Paint.Gradient)
			if len(stops) == 0 {
				continue
			}
			c = stops[0].Color
		}
		alpha := float64(c.A)
		for s, hops := int(it.Parent), 0; s >= 0 && hops <= onerender.ListMaxScopeDepth+1; s, hops = int(items[s].Parent), hops+1 {
			sc := &items[s]
			closed := sc.Match >= 0 && int(sc.Match) < t
			switch sc.Kind {
			case onerender.ItemPushGroup:
				if closed && sc.Blend != onerender.BlendNormal {
					return color.NRGBA{}, false
				}
				alpha *= sc.Opacity
			case onerender.ItemPushMaskLayer:
				continue scan // fills inside mask layers shape a mask only
			case onerender.ItemPushFilter, onerender.ItemPushMask:
				if closed {
					return color.NRGBA{}, false
				}
			}
		}
		a8 := int(math.Floor(math.Min(math.Max(alpha, 0), 1)*255 + 0.5))
		if a8 == 0 {
			continue
		}
		stack = append(stack, layerColor{float64(c.R) * 255, float64(c.G) * 255, float64(c.B) * 255, a8})
		if a8 == 255 {
			break
		}
	}
	r, g, bl := 255.0, 255.0, 255.0
	for k := len(stack) - 1; k >= 0; k-- {
		l := stack[k]
		a := float64(l.a) / 255
		mix := func(src, dst float64) float64 {
			return math.Floor(float64(float64(math.Floor(src+0.5))*a) + float64(dst*(1-a)) + 0.5)
		}
		r, g, bl = mix(l.r, r), mix(l.g, g), mix(l.b, bl)
	}
	return color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(bl), A: 255}, true
}

// covers reports whether the half-open rectangle holds the point.
func covers(r onerender.Rect, x, y float64) bool {
	return r.W > 0 && r.H > 0 && x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// formState sets the form facts of an element.
func (b *builder) formState(i int, n *Node, selCount map[int]int) {
	switch n.Tag {
	case "input":
		n.HasInputValue = true
		typ, _ := b.t.Attr(n.ID, "type")
		// A hidden input and the buttons hold their value attribute; the
		// page keeps state for the controls a user edits.
		if st, ok := b.p.State(n.ID); ok && !asciiEq(typ, "hidden") {
			n.InputValue, n.Checked = st.Value, st.Checked
		} else {
			n.InputValue, _ = b.t.Attr(n.ID, "value")
		}
		if n.InputValue == "" && (asciiEq(typ, "checkbox") || asciiEq(typ, "radio")) {
			if _, has := b.t.Attr(n.ID, "value"); !has {
				n.InputValue = "on"
			}
		}
	case "textarea":
		n.HasTextValue = true
		if st, ok := b.p.State(n.ID); ok {
			n.TextValue = st.Value
		}
	case "option":
		// the select is the parent, or the parent's parent beneath an optgroup
		sel := n.Parent
		for hops := 0; sel >= 0 && hops < 2 && b.nodes[sel].Tag != "select"; hops++ {
			sel = b.nodes[sel].Parent
		}
		if sel < 0 || b.nodes[sel].Tag != "select" {
			return
		}
		ord := selCount[sel]
		selCount[sel]++
		if st, ok := b.p.State(b.nodes[sel].ID); ok {
			for _, k := range st.SelectedIndexes {
				if k == ord {
					n.Selected = true
				}
			}
		}
	}
}

func asciiEq(a, lower string) bool {
	if len(a) != len(lower) {
		return false
	}
	for i := 0; i < len(a); i++ {
		c := a[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}
