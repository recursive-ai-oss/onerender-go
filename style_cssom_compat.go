package onerender

import (
	"sort"
	"strconv"
	"strings"
)

// CSSOM answers for values browsers accept that the cascade drops or keeps
// unexpanded: legacy keyword spellings (writing-mode: tb-rl), the
// contain-intrinsic-size shorthand, overflow-anchor: visible and the
// validation of font-variation-settings, scroll-margin and
// text-combine-upright. The declarations of the element are replayed in
// order, as for the other whole shorthands.

// compatValue rewrites the cascade's value v of name to the one browsers
// resolve. ok is false when v stands.
func (p *Page) compatValue(id NodeID, name, v string) (string, bool) {
	switch name {
	case "overflow", "overflow-x", "overflow-y":
		// see textareaOverflow
		if strings.Contains(v, "visible") && p.tree.Tag(id) == "textarea" {
			v = strings.ReplaceAll(v, "visible", "auto")
			if v == "auto auto" {
				v = "auto"
			}
			return v, true
		}
	case "contain-intrinsic-width", "contain-intrinsic-height", "contain-intrinsic-inline-size", "contain-intrinsic-block-size":
		return p.containIntrinsicLonghand(id, name)
	case "writing-mode":
		return p.legacyKeyword(id, name, v, legacyWritingMode)
	case "text-orientation":
		return p.legacyKeyword(id, name, v, legacyTextOrientation)
	case "overflow-anchor":
		return p.legacyKeyword(id, name, v, func(s string) (string, bool) {
			if s == "visible" {
				return s, true
			}
			return "", false
		})
	case "text-combine-upright":
		// The digits form takes an integer from 2 to 4 (CSS Writing Modes 4
		// section 9.1); a larger one makes the declaration invalid.
		if f := strings.Fields(v); len(f) == 2 && f[0] == "digits" {
			if n, err := strconv.Atoi(f[1]); err != nil || n < 2 || n > 4 {
				return "none", true
			}
		}
	case "font-variation-settings":
		if s, ok := p.variationSettings(id, v); ok {
			return s, true
		}
	}
	return "", false
}

func legacyWritingMode(s string) (string, bool) {
	// CSS Writing Modes 4 section 3.1: the SVG 1.1 values are aliases.
	switch s {
	case "lr", "lr-tb", "rl", "rl-tb":
		return "horizontal-tb", true
	case "tb", "tb-rl":
		return "vertical-rl", true
	}
	return "", false
}

func legacyTextOrientation(s string) (string, bool) {
	// sideways-right is the old name of sideways (CSS Writing Modes 4
	// section 5.1).
	if s == "sideways-right" {
		return "sideways", true
	}
	return "", false
}

// legacyKeyword gives the alias of the last declaration of name the cascade
// could not read, when no declaration it could read set the property on n.
func (p *Page) legacyKeyword(id NodeID, name, v string, alias func(string) (string, bool)) (string, bool) {
	n := p.DOMNode(id)
	if !n.Valid() || p.styles == nil {
		return "", false
	}
	cs := p.styles.ComputedStyle(n)
	if cs == nil {
		return "", false
	}
	if src, ok := cs.Source(name); ok && !src.Initial && !src.Inherited {
		return "", false
	}
	found, ok := "", false
	for _, d := range declaredWhere(p.styles, n, func(x string) bool { return x == name }) {
		if r, good := alias(asciiLower(trimSpace(d.value))); good {
			found, ok = r, true
		}
	}
	return found, ok
}

// containIntrinsicLonghand expands contain-intrinsic-size, which the cascade
// keeps whole, into the longhand name (CSS Sizing 4 section 5.2). One value
// stands for both axes; each is an optional auto followed by none or a
// non-negative length. A longhand declared after the shorthand keeps the
// cascade's value.
func (p *Page) containIntrinsicLonghand(id NodeID, name string) (string, bool) {
	n := p.DOMNode(id)
	if !n.Valid() || p.styles == nil {
		return "", false
	}
	vertical := false
	if st := p.tree.Style(id); st != nil {
		vertical = st.WritingMode != WritingModeHorizontalTb
	}
	axisOf := func(x string) (isW bool) {
		switch x {
		case "contain-intrinsic-width":
			return true
		case "contain-intrinsic-height":
			return false
		case "contain-intrinsic-inline-size":
			return !vertical
		}
		return vertical // block-size
	}
	width := axisOf(name)
	c := p.cssomUnits(id)
	val, set := "", false
	for _, d := range declaredWhere(p.styles, n, func(x string) bool {
		return x == "contain-intrinsic-size" || strings.HasPrefix(x, "contain-intrinsic-") && x != "contain-intrinsic-size"
	}) {
		if d.name != "contain-intrinsic-size" {
			if axisOf(d.name) == width {
				set = false
			}
			continue
		}
		w, h, ok := parseContainIntrinsicPair(d.value, c)
		if !ok {
			continue
		}
		set = true
		if width {
			val = w
		} else {
			val = h
		}
	}
	return val, set
}

// parseContainIntrinsicPair reads the one or two values of
// contain-intrinsic-size as computed text.
func parseContainIntrinsicPair(v string, c unitCtx) (w, h string, ok bool) {
	var groups []string
	f := splitTokens(trimSpace(v))
	for i := 0; i < len(f); i++ {
		g := asciiLower(f[i])
		if g == "auto" {
			if i+1 >= len(f) {
				return "", "", false
			}
			i++
			g += " " + f[i]
		}
		groups = append(groups, g)
	}
	if len(groups) < 1 || len(groups) > 2 {
		return "", "", false
	}
	for i, g := range groups {
		body := strings.TrimPrefix(g, "auto ")
		if body == "none" {
			continue
		}
		if strings.ContainsRune(body, '%') {
			return "", "", false
		}
		l, good := ParseLength(pxify(body, c, true))
		if !good || l.Kind != LengthPx || l.Px < 0 {
			return "", "", false
		}
		pre := ""
		if len(g) != len(body) {
			pre = "auto "
		}
		groups[i] = pre + fmtNum(l.Px) + "px"
	}
	if len(groups) == 1 {
		return groups[0], groups[0], true
	}
	return groups[0], groups[1], true
}

// cssomUnits is the unit context of an element for CSSOM rewrites.
func (p *Page) cssomUnits(id NodeID) unitCtx {
	c := unitCtx{fs: 16, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height}
	if root := p.tree.Style(p.tree.root); root != nil {
		c.rootFs = root.FontSize
	}
	if st := p.tree.Style(id); st != nil {
		c.fs = st.FontSize
	}
	return c
}

// scrollMarginText serializes a scroll-margin or scroll-padding edge. A
// percentage is not valid for scroll-margin (CSS Scroll Snap 1 section 4.1),
// so the declaration is dropped and the initial 0px stands.
func scrollMarginText(v string, c unitCtx) string {
	if strings.ContainsRune(v, '%') || cssWideKeyword(v) {
		return "0px"
	}
	s := pxify(v, c, true)
	if l, ok := ParseLength(s); ok && l.Kind == LengthPx {
		return fmtNum(l.Px) + "px"
	}
	return s
}

// variationSettings validates and normalizes font-variation-settings (CSS
// Fonts 4 section 9.6): tags are four printable ASCII characters, the last
// setting of a tag wins and browsers list the settings by tag. An invalid
// value drops the declaration, so the inherited value stands.
func (p *Page) variationSettings(id NodeID, v string) (string, bool) {
	if v == "normal" || v == "" || cssWideKeyword(v) {
		return "", false
	}
	type setting struct {
		tag string
		val float64
	}
	var list []setting
	good := true
	for _, item := range splitTopCommas(v) {
		item = trimSpace(item)
		if len(item) < 3 || (item[0] != '"' && item[0] != '\'') {
			good = false
			break
		}
		q := item[0]
		end := strings.IndexByte(item[1:], q)
		if end != 4 {
			good = false
			break
		}
		tag := item[1:5]
		for i := 0; i < 4; i++ {
			if tag[i] < 0x20 || tag[i] > 0x7e {
				good = false
			}
		}
		num, err := strconv.ParseFloat(trimSpace(item[6:]), 64)
		if !good || err != nil {
			good = false
			break
		}
		replaced := false
		for i := range list {
			if list[i].tag == tag {
				list[i].val, replaced = num, true
			}
		}
		if !replaced {
			list = append(list, setting{tag, num})
		}
	}
	if !good {
		if par := p.tree.Parent(id); par != NoNode && p.tree.Kind(par) == NodeElement {
			if s, ok := p.ResolvedValue(par, "", "font-variation-settings"); ok {
				return s, true
			}
		}
		return "normal", true
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].tag < list[j].tag })
	var b strings.Builder
	for i, s := range list {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(`"` + s.tag + `" ` + fmtNum(s.val))
	}
	return b.String(), true
}
