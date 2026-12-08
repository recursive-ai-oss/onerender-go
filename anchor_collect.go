package onerender

import (
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onehtml/css"
)

// The cascade drops a declaration that holds an anchor() or anchor-size()
// function, because the typed value layer does not know them, and it does not
// know @position-try rules either. Both are read again from the text of the
// document's style sheets and style attributes here, and the rules are
// matched and ordered the way the cascade orders declarations (importance,
// style attribute before sheets, specificity, source order).

// maxAnchorRules bounds how many rules a document is scanned for.
const maxAnchorRules = 4096

// anchorRule is a style rule with a declaration an anchor function made the
// cascade drop.
type anchorRule struct {
	sels  []*onehtml.Selector
	specs []onehtml.Specificity
	// pseudos holds, per selector, the pseudo-element it ends in ("" for
	// none); the selector itself matches the originating element.
	pseudos []string
	pos     int
	decls   []droppedDecl
}

type droppedDecl struct {
	name, value string
	important   bool
	// later names the declarations after this one in the same rule: one that
	// sets the same property wins over it, as the cascade orders them.
	later []string
}

// laterCovers reports whether a later declaration named n sets the longhand.
func laterCovers(later []string, longhand string) bool {
	for _, n := range later {
		switch {
		case n == longhand:
			return true
		case n == "inset" && (longhand == "top" || longhand == "right" || longhand == "bottom" || longhand == "left"):
			return true
		case n == "margin" && strings.HasPrefix(longhand, "margin-"):
			return true
		case n == "place-self" && (longhand == "align-self" || longhand == "justify-self"):
			return true
		}
	}
	return false
}

// tryDecl is one declaration of a @position-try rule.
type tryDecl struct{ name, value string }

// anchorSheets is what the page keeps of its anchor positioning rules.
type anchorSheets struct {
	rules []anchorRule
	tries map[string][]tryDecl
}

// anchorNames lists the properties whose presence makes a document use anchor
// positioning.
func anchorPropertyName(n string) bool {
	switch asciiLower(n) {
	case "anchor-name", "anchor-scope", "position-anchor", "position-area",
		"position-try", "position-try-fallbacks", "position-try-order", "position-visibility":
		return true
	}
	return false
}

// hasAnchorFn reports whether a value holds an anchor function.
func hasAnchorFn(v string) bool {
	for i := 0; i+7 <= len(v); i++ {
		if v[i] != 'a' && v[i] != 'A' {
			continue
		}
		if i > 0 {
			if c := v[i-1]; isAlpha(c) || c == '-' || c == '_' || c >= '0' && c <= '9' {
				continue
			}
		}
		rest := asciiLower(v[i:min(len(v), i+13)])
		if strings.HasPrefix(rest, "anchor(") || strings.HasPrefix(rest, "anchor-size(") {
			return true
		}
	}
	return false
}

// anchorDecl reports whether a declaration belongs to anchor positioning.
func anchorDecl(name, value string) bool {
	if anchorPropertyName(name) {
		return true
	}
	switch asciiLower(name) {
	case "align-self", "justify-self", "place-self":
		return strings.Contains(asciiLower(value), "anchor-center")
	}
	return hasAnchorFn(value)
}

func attrUsesAnchor(s string) bool {
	if !strings.Contains(s, "anchor") && !strings.Contains(s, "position-") {
		return false
	}
	for _, d := range splitDeclarations(s) {
		if anchorDecl(d.name, d.value) {
			return true
		}
	}
	return false
}

// docUsesAnchor reports whether the document uses anchor positioning.
func docUsesAnchor(doc *onehtml.Document) bool {
	for _, sh := range doc.Stylesheets() {
		for r := range sh.Rules() {
			if strings.HasPrefix(r.Selector(), "@position-try ") {
				return true
			}
			for d := range r.Declarations() {
				if anchorDecl(d.Name, d.Value) {
					return true
				}
			}
		}
	}
	root := doc.DocumentElement()
	if !root.Valid() {
		return false
	}
	check := func(n onehtml.Node) bool {
		if n.Kind() != onehtml.ElementNode {
			return false
		}
		a, ok := n.Attribute("style")
		return ok && attrUsesAnchor(a.Value())
	}
	if check(root) {
		return true
	}
	for n := range root.Descendants() {
		if check(n) {
			return true
		}
	}
	return false
}

// mediaEnv is the environment media queries and @supports conditions see.
func (p *Page) mediaEnv() css.Environment {
	env := css.Environment{Print: p.opts.Print, Width: p.opts.Width, Height: p.opts.Height, DevicePixelRatio: p.opts.DevicePixelRatio, ReducedMotion: p.opts.ReducedMotion}
	if p.opts.DarkScheme {
		env.ColorScheme = "dark"
	}
	return env
}

// collectAnchorSheets reads the anchor positioning rules of the document.
func (p *Page) collectAnchorSheets() *anchorSheets {
	if p.doc == nil {
		return nil
	}
	env := p.mediaEnv()
	out := &anchorSheets{}
	for _, sh := range p.doc.Stylesheets() {
		for r := range sh.Rules() {
			sel := r.Selector()
			if strings.HasPrefix(sel, "@position-try ") {
				if !atRulesApply(r.AtRules(), env) {
					continue
				}
				name := trimSpace(sel[len("@position-try "):])
				if !isDashedIdent(name) {
					continue
				}
				var ds []tryDecl
				for d := range r.Declarations() {
					if len(ds) < 256 {
						ds = append(ds, tryDecl{asciiLower(d.Name), d.Value})
					}
				}
				if out.tries == nil {
					out.tries = map[string][]tryDecl{}
				}
				// Rules of one name cascade like keyframes: the last one
				// replaces the others.
				if len(out.tries) < 4096 {
					out.tries[name] = ds
				}
				continue
			}
			if strings.HasPrefix(sel, "@") || len(out.rules) >= maxAnchorRules {
				continue
			}
			var ds []droppedDecl
			var names []string
			for d := range r.Declarations() {
				if len(names) < 4096 {
					names = append(names, asciiLower(d.Name))
				}
			}
			idx := -1
			for d := range r.Declarations() {
				idx++
				if hasAnchorFn(d.Value) || asciiLower(d.Name) == "align-self" || asciiLower(d.Name) == "justify-self" || asciiLower(d.Name) == "place-self" {
					var later []string
					if idx+1 < len(names) {
						later = names[idx+1:]
					}
					ds = append(ds, droppedDecl{asciiLower(d.Name), d.Value, d.Important, later})
				}
			}
			if len(ds) == 0 || !atRulesApply(r.AtRules(), env) {
				continue
			}
			ar := anchorRule{pos: r.Span().Start, decls: ds}
			for _, part := range splitTopCommas(sel) {
				s, err := onehtml.CompileSelector(trimSpace(part))
				if err != nil {
					continue
				}
				pseudo := ""
				if pe := s.PseudoElement(0); pe != "" {
					// A selector with a pseudo-element never matches an
					// element, so the rule is kept for the originating element
					// without its last compound's pseudo-element.
					stripped, ok := stripPseudoElement(trimSpace(part), pe)
					if !ok {
						continue
					}
					s2, err := onehtml.CompileSelector(stripped)
					if err != nil {
						continue
					}
					spec := s.Specificity(0)
					ar.sels = append(ar.sels, s2)
					ar.specs = append(ar.specs, spec)
					ar.pseudos = append(ar.pseudos, pe)
					continue
				}
				ar.sels = append(ar.sels, s)
				ar.pseudos = append(ar.pseudos, pseudo)
				ar.specs = append(ar.specs, s.Specificity(0))
			}
			if len(ar.sels) > 0 {
				out.rules = append(out.rules, ar)
			}
		}
	}
	return out
}

// anchorCand is a declaration competing for a property.
type anchorCand struct {
	value     string
	important bool
	inline    bool
	spec      onehtml.Specificity
	pos       int
	ok        bool
}

func (a anchorCand) beats(b anchorCand) bool {
	if !b.ok {
		return a.ok
	}
	if a.important != b.important {
		return a.important
	}
	if a.inline != b.inline {
		return a.inline
	}
	if c := a.spec.Compare(b.spec); c != 0 {
		return c > 0
	}
	return a.pos >= b.pos
}

// fixAnchor fills in the anchor positioning part of the style of element n.
func (p *Page) fixAnchor(st *Style, cs *onehtml.ComputedStyle, n onehtml.Node) {
	u := unitCtx{fs: st.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height}
	if p.fonts != nil && p.fonts.root != nil {
		u.rootFs = p.fonts.root.FontSize / p.fonts.root.effZoom()
	}
	a := parseAnchorStyle(cs.Get, u)
	if a == nil && (st.Position == PositionAbsolute || st.Position == PositionFixed) {
		a = &anchorStyle{u: u, vis: pvAnchorVisible}
	}
	if a == nil {
		return
	}
	if st.Position == PositionAbsolute || st.Position == PositionFixed {
		p.recoverAnchorDecls(a, st, cs, n, "")
	}
	center := st.Grid.AlignSelf.Kind == AlignAnchorCenter || st.Grid.JustifySelf.Kind == AlignAnchorCenter
	if !center && a.decl.empty() && len(a.names) == 0 && !a.scopeAll && len(a.scope) == 0 && a.pos.kind == paNormal && !a.area.set && len(a.tries) == 0 && a.vis == pvAnchorVisible {
		return
	}
	st.anchor = a
}

// fixAnchorPseudo fills in the anchor positioning part of the style of a
// generated pseudo-element: the same as for an element, with the rules whose
// selector ends in that pseudo-element.
func (p *Page) fixAnchorPseudo(st *Style, cs *onehtml.ComputedStyle, n onehtml.Node, name string) {
	u := unitCtx{fs: st.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height}
	if p.fonts != nil && p.fonts.root != nil {
		u.rootFs = p.fonts.root.FontSize / p.fonts.root.effZoom()
	}
	a := parseAnchorStyle(cs.Get, u)
	if a == nil && (st.Position == PositionAbsolute || st.Position == PositionFixed) {
		a = &anchorStyle{u: u, vis: pvAnchorVisible}
	}
	if a == nil {
		return
	}
	if st.Position == PositionAbsolute || st.Position == PositionFixed {
		p.recoverAnchorDecls(a, st, cs, n, name)
	}
	st.anchor = a
}

// recoverAnchorDecls finds the declarations with anchor functions (and the
// alignments naming anchor-center, which the cascade also drops) that win for
// element n.
func (p *Page) recoverAnchorDecls(a *anchorStyle, st *Style, cs *onehtml.ComputedStyle, n onehtml.Node, pseudo string) {
	sh := p.anchorSheets
	rtl := st.Direction == DirectionRTL
	mode := st.WritingMode
	var cands [nAnchorProps]anchorCand
	consider := func(name, value string, c anchorCand, later []string) {
		for i := anchorProp(0); i < apArea; i++ {
			if laterCovers(later, anchorPropNames[i]) {
				continue
			}
			v, ok := declValueFor(name, value, anchorPropNames[i], rtl, mode)
			if !ok && i >= apAlignSelf {
				if name == "place-self" {
					f := splitTokens(value)
					switch {
					case len(f) == 0:
					case i == apAlignSelf:
						v, ok = f[0], true
					case len(f) > 1:
						v, ok = f[1], true
					default:
						v, ok = f[0], true
					}
				}
			}
			if !ok {
				continue
			}
			c.value = trimSpace(v)
			// anchor() is only valid in the inset properties.
			if i >= apWidth && i < apAlignSelf && hasAnchorCall(c.value) {
				continue
			}
			if i >= apAlignSelf && !strings.Contains(asciiLower(c.value), "anchor-center") {
				continue
			}
			if i < apAlignSelf && !hasAnchorFn(c.value) {
				continue
			}
			c.ok = true
			if c.beats(cands[i]) {
				cands[i] = c
			}
		}
	}
	if sh != nil {
		for ri := range sh.rules {
			r := &sh.rules[ri]
			best := -1
			for si, s := range r.sels {
				if r.pseudos[si] == pseudo && s.Matches(n) && (best < 0 || r.specs[si].Compare(r.specs[best]) > 0) {
					best = si
				}
			}
			if best < 0 {
				continue
			}
			for _, d := range r.decls {
				consider(d.name, stripImportant(d.value), anchorCand{important: d.important || strings.HasSuffix(trimSpace(d.value), "!important"), spec: r.specs[best], pos: r.pos}, d.later)
			}
		}
	}
	if at, ok := n.Attribute("style"); ok && pseudo == "" && attrUsesAnchor(at.Value()) {
		for _, d := range splitDeclarations(at.Value()) {
			v := trimSpace(d.value)
			imp := len(v) > 10 && asciiLower(v[len(v)-10:]) == "!important"
			consider(asciiLower(d.name), stripImportant(v), anchorCand{important: imp, inline: true}, nil)
		}
	}
	for i := anchorProp(0); i < apArea; i++ {
		c := cands[i]
		if !c.ok {
			continue
		}
		if i >= apAlignSelf {
			// The cascade keeps the value it knows for the alignments, so the
			// declaration only matters when it wins over what it reports.
			if src, ok := cs.Source(anchorPropNames[i]); ok && !src.Initial && !src.Inherited && !p.candWins(c, src, n, anchorPropNames[i], pseudo) {
				continue
			}
			a.decl[i] = c.value
			continue
		}
		if src, ok := cs.Source(anchorPropNames[i]); ok && !src.Initial && !src.Inherited && !p.candWins(c, src, n, anchorPropNames[i], pseudo) {
			continue
		}
		a.decl[i] = c.value
	}
}

// candWins reports whether a recovered declaration beats the one that won the
// cascade for a longhand.
func (p *Page) candWins(c anchorCand, src onehtml.Source, n onehtml.Node, name, pseudo string) bool {
	switch {
	case src.Kind == onehtml.SourceHint || src.Origin != onehtml.OriginAuthor:
		return true
	case src.Important != c.important:
		return c.important
	case (src.Kind == onehtml.SourceInline) != c.inline:
		return c.inline
	case c.inline:
		return true
	}
	if pseudo != "" {
		// The cascade lists matched rules per element only: find the winning
		// rule's specificity from its selector list.
		var best onehtml.Specificity
		found := false
		for _, part := range splitTopCommas(src.Selector) {
			s, err := onehtml.CompileSelector(trimSpace(part))
			if err != nil || s.PseudoElement(0) != pseudo {
				continue
			}
			stripped, ok := stripPseudoElement(trimSpace(part), pseudo)
			if !ok {
				continue
			}
			s2, err := onehtml.CompileSelector(stripped)
			if err != nil || !s2.Matches(n) {
				continue
			}
			if sp := s.Specificity(0); !found || sp.Compare(best) > 0 {
				best, found = sp, true
			}
		}
		return !found || c.spec.Compare(best) >= 0
	}
	for _, r := range p.styles.MatchedRules(n) {
		if r.Origin == src.Origin && r.Sheet == src.Sheet && r.Selector == src.Selector && r.Layer == src.Layer {
			return c.spec.Compare(r.Specificity) >= 0
		}
	}
	return true
}

// hasAnchorCall reports whether a value holds anchor() (not anchor-size()).
func hasAnchorCall(v string) bool {
	for i := 0; i+7 <= len(v); i++ {
		if (v[i] == 'a' || v[i] == 'A') && asciiLower(v[i:i+7]) == "anchor(" {
			if i == 0 || !(isAlpha(v[i-1]) || v[i-1] == '-' || v[i-1] == '_' || v[i-1] >= '0' && v[i-1] <= '9') {
				return true
			}
		}
	}
	return false
}

// noteAnchorDep keeps anchorDep and the rules read from the sheets current
// across an edit.
func (p *Page) noteAnchorDep(cs *onehtml.ChangeSet) {
	if cs.Impact()&onehtml.ImpactStyleSheets != 0 {
		p.anchorDep = p.anchorDep || docUsesAnchor(p.doc)
		p.anchorSheets = nil
		if p.anchorDep {
			p.anchorSheets = p.collectAnchorSheets()
		}
		return
	}
	if p.anchorDep {
		return
	}
	for _, ch := range cs.Changes {
		if ch.Kind&onehtml.ChangeAttributes != 0 {
			for _, a := range ch.Attrs {
				if a.HasNew && a.Name == "style" && attrUsesAnchor(a.New) {
					p.anchorDep = true
				}
			}
		}
		if ch.Kind&onehtml.ChangeAdded != 0 && ch.Node.Kind() == onehtml.ElementNode {
			if a, ok := ch.Node.Attribute("style"); ok && attrUsesAnchor(a.Value()) {
				p.anchorDep = true
			}
		}
	}
}

// stripPseudoElement removes a trailing ::name (or the legacy :name) from a
// selector, so the rest can be matched against the originating element. It
// reports false when the selector does not end in that pseudo-element.
func stripPseudoElement(sel, name string) (string, bool) {
	n := len(name)
	if len(sel) > n+2 && sel[len(sel)-n-2:len(sel)-n] == "::" && asciiLower(sel[len(sel)-n:]) == name {
		return trimSpace(sel[:len(sel)-n-2]), true
	}
	if len(sel) > n+1 && sel[len(sel)-n-1] == ':' && asciiLower(sel[len(sel)-n:]) == name {
		return trimSpace(sel[:len(sel)-n-1]), true
	}
	return "", false
}
