package onerender

import (
	"recursiveai.org/go/onehtml"
)

// @starting-style (CSS Transitions 2 section 3.3).
//
// The starting style of an element is its after-change style with the rules
// inside @starting-style applied as well, as ordinary grouped rules and in
// their place in the cascade. The cascade drops those rules, so the page
// builds a second cascade over the same document whose style sheets have the
// @starting-style wrappers removed. That cascade is asked only for elements
// that have no before-change style (new elements, and elements that were not
// rendered), and only when some sheet uses the rule.

// unwrapStartingStyle returns css with every @starting-style rule replaced by
// its block's contents, and whether there was any. Comments and strings are
// skipped, and nested wrappers unwrap too.
func unwrapStartingStyle(css string) (string, bool) {
	if !containsFold(css, "starting-style") {
		return css, false
	}
	var out []byte
	found := false
	last := 0
	i := 0
	n := len(css)
	for i < n {
		c := css[i]
		switch {
		case c == '/' && i+1 < n && css[i+1] == '*':
			j := i + 2
			for j+1 < n && !(css[j] == '*' && css[j+1] == '/') {
				j++
			}
			i = j + 2
		case c == '"' || c == '\'':
			i = skipCSSString(css, i)
		case c == '\\':
			i += 2
		case c == '@' && hasPrefixFold(css[i+1:], "starting-style"):
			j := i + 1 + len("starting-style")
			for j < n && (css[j] == ' ' || css[j] == '\t' || css[j] == '\n' || css[j] == '\r' || css[j] == '\f') {
				j++
			}
			if j >= n || css[j] != '{' {
				i++
				continue
			}
			end := matchCSSBlock(css, j)
			out = append(out, css[last:i]...)
			out = append(out, ' ')
			inner := css[j+1 : end]
			if u, ok := unwrapStartingStyle(inner); ok {
				inner = u
			}
			out = append(out, inner...)
			out = append(out, ' ')
			found = true
			if end < n {
				end++
			}
			last, i = end, end
		default:
			i++
		}
	}
	if !found {
		return css, false
	}
	out = append(out, css[last:]...)
	return string(out), true
}

// skipCSSString returns the index after the string that starts at i.
func skipCSSString(s string, i int) int {
	q := s[i]
	i++
	for i < len(s) {
		switch s[i] {
		case '\\':
			i += 2
			continue
		case q:
			return i + 1
		case '\n':
			return i
		}
		i++
	}
	return len(s)
}

// matchCSSBlock returns the index of the '}' that closes the '{' at open, or
// len(s) when the block is not closed.
func matchCSSBlock(s string, open int) int {
	depth := 0
	i := open
	for i < len(s) {
		switch s[i] {
		case '/':
			if i+1 < len(s) && s[i+1] == '*' {
				j := i + 2
				for j+1 < len(s) && !(s[j] == '*' && s[j+1] == '/') {
					j++
				}
				i = j + 2
				continue
			}
		case '"', '\'':
			i = skipCSSString(s, i)
			continue
		case '\\':
			i += 2
			continue
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return len(s)
}

// startingState is the second cascade, kept for one cascade of the page.
type startingState struct {
	forDoc    *onehtml.Document
	forStyles *onehtml.Styles
	doc       *onehtml.Document
	styles    *onehtml.Styles
}

// startingStyles returns the cascade of starting styles and its document, or
// false when no style sheet of the page uses @starting-style.
func (p *Page) startingStyles() (*onehtml.Styles, *onehtml.Document, bool) {
	if p.doc == nil || p.styles == nil {
		return nil, nil, false
	}
	if s := p.starting; s != nil && s.forDoc == p.doc && s.forStyles == p.styles {
		return s.styles, s.doc, s.styles != nil
	}
	s := &startingState{forDoc: p.doc, forStyles: p.styles}
	p.starting = s
	var edits []onehtml.Edit
	for n := range p.doc.Nodes() {
		if n.Kind() != onehtml.ElementNode || n.Name() != "style" {
			continue
		}
		txt := n.TextContent()
		if u, ok := unwrapStartingStyle(txt); ok {
			edits = append(edits, onehtml.ReplaceText(n, u))
		}
	}
	linked := false
	for _, r := range p.fetched {
		if r.ok && containsFold(string(r.data), "starting-style") {
			linked = true
			break
		}
	}
	if len(edits) == 0 && !linked {
		return nil, nil, false
	}
	s.doc = p.doc
	if len(edits) > 0 {
		nd, _, err := p.doc.Apply(edits...)
		if err != nil || nd == nil {
			return nil, nil, false
		}
		s.doc = nd
	}
	resolve := func(u string) ([]byte, bool) {
		d, ok := p.fetch(u)
		if ok {
			if x, was := unwrapStartingStyle(string(d)); was {
				return []byte(x), true
			}
		}
		return d, ok
	}
	opts := append([]onehtml.StyleOption{onehtml.WithStyleContext(p.styleContext())}, p.styleOpts...)
	opts = append(opts, onehtml.WithStylesheetResolver(resolve))
	s.styles = s.doc.Style(opts...)
	return s.styles, s.doc, true
}

// startingStyleOf is the computed starting style of the element n of the
// page's document, or nil when the page has none.
func (p *Page) startingStyleOf(n onehtml.Node) *onehtml.ComputedStyle {
	st, doc, ok := p.startingStyles()
	if !ok {
		return nil
	}
	sn := doc.NodeAt(n.Index())
	if !sn.Valid() {
		return nil
	}
	return st.ComputedStyle(sn)
}
