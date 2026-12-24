package onerender

import (
	"slices"
	"strings"

	"recursiveai.org/go/onehtml"
)

// maxRegisteredProperties bounds one call of [Page.RegisterProperties].
const maxRegisteredProperties = 4096

// RegisterProperties registers custom properties for the loaded document, as
// CSS.registerProperty does for a script (CSS Properties and Values API 1).
// The list replaces the one given before; nil takes the registrations away. A
// registration that is not valid is left out, as an @property rule would be,
// and only the first 4096 are read. HasInitialValue false gives no initial
// value. The next load forgets the list.
//
// Unlike in browsers, an @property rule in an author style sheet wins over a
// registration of the same name.
func (p *Page) RegisterProperties(regs []onehtml.PropertyRegistration) {
	if p.doc == nil || p.styles == nil {
		return
	}
	var b strings.Builder
	for _, r := range regs[:min(len(regs), maxRegisteredProperties)] {
		// Text that would leave its place in the rule is not a registration.
		if !strings.HasPrefix(r.Name, "--") || strings.ContainsAny(r.Name, " \t\r\n\f{};:\"'\\()/") ||
			strings.ContainsAny(r.Syntax, "{};\"\\\r\n\f") || strings.ContainsAny(r.InitialValue, "{};") {
			continue
		}
		inherits := "false"
		if r.Inherits {
			inherits = "true"
		}
		b.WriteString("@property " + r.Name + " { syntax: \"" + r.Syntax + "\"; inherits: " + inherits + ";")
		if r.HasInitialValue {
			b.WriteString(" initial-value: " + r.InitialValue + ";")
		}
		b.WriteString(" }\n")
	}
	sheet := onehtml.WithUserStylesheet(b.String())
	if p.propsAt > 0 {
		p.styleOpts[p.propsAt-1] = sheet
	} else {
		// Before the options the caller gave, which stay last.
		p.styleOpts = slices.Insert(p.styleOpts, p.userFrom, sheet)
		p.userFrom++
		p.propsAt = p.userFrom
	}
	// Class keys hold declarations as written, so var() would keep an old
	// value.
	clear(p.classes)
	p.recascade()
}
