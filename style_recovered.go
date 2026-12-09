package onerender

import (
	"strings"

	"recursiveai.org/go/onehtml"
)

// The cascade drops a clip rectangle that writes a zero without a unit, which
// browsers accept (CSS Values 4 section 5.1.1: a zero length may be unitless
// where the grammar allows it, and CSS Masking 1 section 5.1 takes <length>
// offsets). The declaration never reaches the matched rules, so it is read
// again from the text of the document's style sheets and its style
// attributes.

// maxDroppedRules bounds how many such rules a document is scanned for.
const maxDroppedRules = 4096

// droppedRule is one style rule that holds a declaration the cascade drops.
type droppedRule struct {
	sel       *onehtml.Selector
	value     string
	important bool
}

// clipBareZero reports whether a clip value is one the cascade drops: a
// rect() with a unitless zero offset (signed or not), or inherit, which would
// inherit such a rect() from the parent.
func clipBareZero(v string) bool {
	v = asciiLower(trimSpace(stripImportant(v)))
	if v == "inherit" {
		return true
	}
	if !strings.HasPrefix(v, "rect(") || !strings.HasSuffix(v, ")") {
		return false
	}
	for _, tok := range strings.FieldsFunc(v[5:len(v)-1], func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
		if bareZeroToken(tok) {
			return true
		}
	}
	return false
}

// bareZeroToken reports whether tok is a zero number written without a unit,
// with an optional sign (CSS Values 4 section 5: a unitless zero is a valid
// length, and -0 and +0 are the same number).
func bareZeroToken(tok string) bool {
	if tok != "" && (tok[0] == '-' || tok[0] == '+') {
		tok = tok[1:]
	}
	digits := false
	for i := 0; i < len(tok); i++ {
		switch {
		case tok[i] == '0':
			digits = true
		case tok[i] != '.':
			return false
		}
	}
	return digits
}

// collectDroppedClips lists the rules of the document's style sheets that
// declare a clip rectangle with a unitless zero, in source order. Rules inside
// conditional at-rules are not read.
func collectDroppedClips(doc *onehtml.Document) []droppedRule {
	var out []droppedRule
	for _, sh := range doc.Stylesheets() {
		for r := range sh.Rules() {
			if len(r.AtRules()) != 0 || strings.HasPrefix(r.Selector(), "@") {
				continue
			}
			for d := range r.Declarations() {
				if asciiLower(d.Name) != "clip" || !clipBareZero(d.Value) || len(out) >= maxDroppedRules {
					continue
				}
				sel, err := onehtml.CompileSelector(r.Selector())
				if err != nil {
					continue
				}
				out = append(out, droppedRule{sel, stripImportant(d.Value), d.Important})
			}
		}
	}
	return out
}

// fixDroppedClip applies a clip rectangle with a unitless zero to an absolutely
// positioned element whose cascaded clip is auto. The last matching
// declaration wins, !important ones before the rest and the style attribute
// before the sheets.
func fixDroppedClip(st *Style, cs *onehtml.ComputedStyle, n onehtml.Node, rules []droppedRule, u unitCtx) {
	if st.ClipPath != "" || cs.Get("clip") != "auto" || (st.Position != PositionAbsolute && st.Position != PositionFixed) {
		return
	}
	v := declaredDroppedClip(n, rules)
	for depth := 0; v != "" && asciiLower(v) == "inherit" && depth < maxClipInherit; depth++ {
		// clip is not inherited, so inherit takes the parent's declared value.
		par := n.Parent()
		if !par.Valid() || par.Kind() != onehtml.ElementNode {
			v = ""
			break
		}
		n = par
		v = declaredDroppedClip(n, rules)
	}
	if v == "" || !clipSyntaxValid(v) {
		return
	}
	v = pxify(v, u, true)
	if c := parseClipProperty(v); c != nil {
		st.ClipPath, st.Paint.Clip = "clip "+v, c
	}
}

// maxClipInherit bounds how many ancestors a chain of clip: inherit is
// followed.
const maxClipInherit = 64

// declaredDroppedClip returns the winning clip text among the dropped rules
// and the style attribute of one element: !important ones before the rest and
// the style attribute before the sheets, the last of each kind winning.
func declaredDroppedClip(n onehtml.Node, rules []droppedRule) string {
	var sheet, sheetImp, attr, attrImp string
	for _, r := range rules {
		if !r.sel.Matches(n) {
			continue
		}
		if r.important {
			sheetImp = r.value
		} else {
			sheet = r.value
		}
	}
	if a, has := n.Attribute("style"); has {
		for _, d := range splitDeclarations(a.Value()) {
			if d.name != "clip" {
				continue
			}
			if v := trimSpace(d.value); len(v) > 10 && asciiLower(v[len(v)-10:]) == "!important" {
				attrImp = stripImportant(v)
			} else {
				attr = v
			}
		}
	}
	v := ""
	for _, c := range [...]string{sheet, attr, sheetImp, attrImp} {
		if c != "" {
			v = c
		}
	}
	return v
}
