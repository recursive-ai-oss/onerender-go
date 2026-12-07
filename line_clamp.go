package onerender

import (
	"strconv"
	"strings"
)

// parseLineClamp reads line-clamp and -webkit-line-clamp (CSS Overflow 4
// section 3.1): none, or a positive integer with an optional block-ellipsis
// (auto, none or a string). An absent ellipsis is auto, the horizontal
// ellipsis character.
func parseLineClamp(st *Style, get func(string) string) {
	v := trimSpace(get("max-lines"))
	if v == "" || v == "none" || v == "auto" {
		v = ""
		for _, name := range [...]string{"line-clamp", "-webkit-line-clamp"} {
			if lv := trimSpace(get(name)); lv != "" && lv != "none" {
				v = lv
				break
			}
		}
	}
	if v == "" || v == "none" {
		return
	}
	var buf [4]string
	n := 0
	ell := "\u2026"
	for _, w := range appendSpaces(buf[:0], v) {
		if k, err := strconv.Atoi(w); err == nil && n == 0 {
			n = k
			continue
		}
		switch asciiLower(w) {
		case "none":
			ell = ""
		case "auto":
		default:
			if len(w) >= 2 && (w[0] == '"' || w[0] == '\'') && w[len(w)-1] == w[0] {
				ell = w[1 : len(w)-1]
			}
		}
	}
	if b := trimSpace(get("block-ellipsis")); b == "none" {
		ell = ""
	} else if len(b) >= 2 && (b[0] == '"' || b[0] == '\'') && b[len(b)-1] == b[0] {
		ell = b[1 : len(b)-1]
	}
	if n > 0 {
		st.LineClamp, st.LineClampEllipsis = n, ell
	} else if ell != "\u2026" {
		// A clamp that lets the height decide still records its ellipsis; it
		// marks the block as clamped for text balancing.
		st.LineClampEllipsis = ell
	}
}

// legacyBox maps the legacy flexible box (display: -webkit-box and
// -webkit-inline-box with -webkit-box-orient, -pack, -align and -flex) onto
// the flex container and item properties, as browsers do. A -webkit-box
// with a vertical orient and a line clamp is a block container that
// establishes a formatting context instead (CSS Overflow 4 section 3.1).
func legacyBox(st *Style, get func(string) string) {
	if g := get("-webkit-box-flex"); g != "" && st.Flex.Grow == 0 {
		if n := numOr(g, 0); n > 0 {
			st.Flex.Grow = n
		}
	}
	d := asciiLower(trimSpace(get("display")))
	if d != "-webkit-box" && d != "-webkit-inline-box" {
		return
	}
	vertical := false
	switch asciiLower(trimSpace(get("-webkit-box-orient"))) {
	case "vertical", "block-axis":
		vertical = true
	}
	if vertical && st.LineClamp > 0 {
		st.Display = DisplayFlowRoot
		if d == "-webkit-inline-box" {
			st.Display = DisplayInlineBlock
		}
		return
	}
	st.Display = DisplayFlex
	if d == "-webkit-inline-box" {
		st.Display = DisplayInlineFlex
	}
	f := &st.Flex
	if vertical {
		f.Direction = FlexColumn
		if asciiLower(trimSpace(get("-webkit-box-direction"))) == "reverse" {
			f.Direction = FlexColumnReverse
		}
	} else if asciiLower(trimSpace(get("-webkit-box-direction"))) == "reverse" {
		f.Direction = FlexRowReverse
	}
	if j := get("justify-content"); j == "" || j == "normal" {
		switch asciiLower(trimSpace(get("-webkit-box-pack"))) {
		case "center":
			f.JustifyContent = parseAlignment("center")
		case "end":
			f.JustifyContent = parseAlignment("flex-end")
		case "justify":
			f.JustifyContent = parseAlignment("space-between")
		}
	}
	if a := get("align-items"); a == "" || a == "normal" {
		switch asciiLower(trimSpace(get("-webkit-box-align"))) {
		case "center":
			f.AlignItems = parseAlignment("center")
		case "end":
			f.AlignItems = parseAlignment("flex-end")
		case "start":
			f.AlignItems = parseAlignment("flex-start")
		case "baseline":
			f.AlignItems = parseAlignment("baseline")
		}
	}
}

func inlineModeVertical(st *Style) bool { return st.WritingMode.Vertical() }

// clampLines applies line-clamp to a block container whose children are laid
// out (CSS Overflow 4 section 3.1). It counts the line boxes of the container
// and of its descendant blocks that share its formatting context, in order;
// when more than st.LineClamp lines exist, the container ends after the
// LineClamp-th one, which gets the block ellipsis. It returns that line's
// bottom in the coordinates children still hold (formatting-context
// positions) and records the line on boxFrag. Blocks that make an
// independent formatting context, such as a fieldset or a table, are skipped
// whole: their lines are not counted and they are never cut.
func (c *layoutCtx) clampLines(boxFrag *Fragment, st *Style) (bottom float64, ok bool) {
	if !c.clampable(boxFrag.Box) {
		return 0, false
	}
	type frame struct {
		f    *Fragment
		top  float64
		next int
	}
	stack := make([]frame, 0, 16)
	stack = append(stack, frame{f: boxFrag})
	count := 0
	var line *Fragment
	var lineBottom float64
	for len(stack) > 0 {
		fr := &stack[len(stack)-1]
		if fr.next >= len(fr.f.Children) {
			stack = stack[:len(stack)-1]
			continue
		}
		ch := fr.f.Children[fr.next]
		fr.next++
		top := fr.top + ch.Y
		if fr.f == boxFrag {
			top = ch.absY
		}
		switch ch.Kind {
		case FragLine:
			count++
			if count == st.LineClamp {
				line, lineBottom = ch, top+ch.H
			} else if count > st.LineClamp {
				boxFrag.clampLine, boxFrag.clampY, boxFrag.clampText = line, lineBottom, st.LineClampEllipsis
				return lineBottom, true
			}
		case FragBox:
			if ch.Box != nil && ch.Box.Kind == BoxBlock && !ch.Box.OutOfFlow && !isBFCRoot(ch.Box, false) && len(stack) < 256 {
				stack = append(stack, frame{f: ch, top: top})
			}
		}
	}
	return 0, false
}

// clampable reports whether a box is a block container that line-clamp
// applies to.
func (c *layoutCtx) clampable(b *Box) bool {
	if b == nil || b.Kind != BoxBlock {
		return false
	}
	switch b.Style.Display {
	case DisplayBlock, DisplayFlowRoot, DisplayInlineBlock, DisplayListItem:
		return true
	}
	return false
}

// lastTextLeaf returns the last text fragment of a line, nil when it has
// none.
func lastTextLeaf(line *Fragment) *Fragment {
	var last *Fragment
	stack := []*Fragment{line}
	for len(stack) > 0 && last == nil {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.Kind == FragText {
			if strings.Trim(f.Text, " \t\n\r") != "" {
				last = f
			}
			continue
		}
		if f.Kind == FragBox {
			continue
		}
		stack = append(stack, f.Children...)
	}
	return last
}
