package onerender

import (
	"strings"

	"recursiveai.org/go/onehtml"
)

// timelineLonghand answers the computed value of a scroll-driven longhand
// whose shorthand the cascade leaves unexpanded: animation-range and its
// longhands, scroll-timeline and view-timeline with theirs. It reads the
// shorthand's text when the longhands were left alone, and reports false for
// any other property.
func timelineLonghand(cs *onehtml.ComputedStyle, name string) (string, bool) {
	if cs == nil {
		return "", false
	}
	switch name {
	case "animation-range", "animation-range-start", "animation-range-end":
		return rangeComputed(cs, name), true
	case "scroll-timeline-name", "scroll-timeline-axis", "scroll-timeline":
		return timelineComputed(cs, "scroll-timeline", strings.TrimPrefix(name, "scroll-timeline"), false), true
	case "view-timeline-name", "view-timeline-axis", "view-timeline-inset", "view-timeline":
		return timelineComputed(cs, "view-timeline", strings.TrimPrefix(name, "view-timeline"), true), true
	}
	return "", false
}

func isRangeName(s string) bool { return parseRangeName(s) != rnNone }

// splitRange splits the text of one animation-range item into its start and
// end bounds (Scroll-driven Animations 1 section 4.4).
func splitRange(item string) (start, end string) {
	toks := animSplit(trimSpace(item), ' ')
	take := func() string {
		if len(toks) == 0 {
			return "normal"
		}
		b := asciiLower(toks[0])
		toks = toks[1:]
		if b != "normal" && isRangeName(b) && len(toks) > 0 && !isRangeName(toks[0]) && asciiLower(toks[0]) != "normal" {
			b += " " + toks[0]
			toks = toks[1:]
		}
		return b
	}
	start = take()
	if len(toks) == 0 {
		if isRangeName(start) {
			return start, start
		}
		return start, "normal"
	}
	end = take()
	return start, end
}

func rangeComputed(cs *onehtml.ComputedStyle, name string) string {
	starts, ends := csList(cs, "animation-range-start"), csList(cs, "animation-range-end")
	allNormal := func(l []string) bool {
		for _, s := range l {
			if asciiLower(s) != "normal" {
				return false
			}
		}
		return true
	}
	if allNormal(starts) && allNormal(ends) {
		if sh := csList(cs, "animation-range"); len(sh) > 0 && !allNormal(sh) {
			starts, ends = nil, nil
			for _, item := range sh {
				s, e := splitRange(item)
				starts, ends = append(starts, s), append(ends, e)
			}
		}
	}
	switch name {
	case "animation-range-start":
		return strings.Join(starts, ", ")
	case "animation-range-end":
		return strings.Join(ends, ", ")
	}
	var out []string
	for i, s := range starts {
		e := animListAt(ends, i, "normal")
		switch {
		case e == s || e == "normal":
			out = append(out, s)
		default:
			out = append(out, s+" "+e)
		}
	}
	if len(out) == 0 {
		return "normal"
	}
	return strings.Join(out, ", ")
}

// timelineComputed gives one longhand ("-name", "-axis", "-inset") or the
// whole shorthand (suffix "") of scroll-timeline or view-timeline.
func timelineComputed(cs *onehtml.ComputedStyle, base, suffix string, view bool) string {
	names, axes := csList(cs, base+"-name"), csList(cs, base+"-axis")
	var insets []string
	if view {
		insets = csList(cs, base+"-inset")
	}
	if len(names) == 0 || len(names) == 1 && asciiLower(names[0]) == "none" {
		names, axes, insets = nil, nil, nil
		for _, item := range csList(cs, base) {
			toks := animSplit(trimSpace(item), ' ')
			if len(toks) == 0 || asciiLower(toks[0]) == "none" {
				names, axes, insets = append(names, "none"), append(axes, "block"), append(insets, "auto")
				continue
			}
			ax, in := "block", ""
			for _, t := range toks[1:] {
				if _, ok := parseAxis(t); ok {
					ax = asciiLower(t)
				} else if in == "" {
					in = t
				} else {
					in += " " + t
				}
			}
			if in == "" {
				in = "auto"
			}
			names, axes, insets = append(names, toks[0]), append(axes, ax), append(insets, in)
		}
	}
	switch suffix {
	case "-name":
		return strings.Join(names, ", ")
	case "-axis":
		return strings.Join(axes, ", ")
	case "-inset":
		return strings.Join(insets, ", ")
	}
	var out []string
	for i, n := range names {
		s := n
		if ax := animListAt(axes, i, "block"); ax != "block" {
			s += " " + ax
		}
		if view {
			if in := animListAt(insets, i, "auto"); in != "auto" {
				s += " " + in
			}
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}
