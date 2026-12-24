package onerender

import (
	"fmt"
	"slices"
	"strings"

	"recursiveai.org/go/onehtml"
)

// maxRegisteredProperties bounds one call of [Page.RegisterProperties].
const maxRegisteredProperties = 4096

// RegisterProperties registers custom properties for the loaded document, as
// CSS.registerProperty does for a script (CSS Properties and Values API 1):
//
//	err := page.RegisterProperties([]onehtml.PropertyRegistration{
//		{Name: "--gap", Syntax: "<length>", InitialValue: "4px", HasInitialValue: true},
//	})
//
// The list replaces the one given before; nil takes the registrations away.
// An empty Syntax is "*", any value. Every syntax but that one needs an initial
// value that matches it. A list with a registration that is not valid, a name
// twice or more than 4096 entries is refused whole: the error names the first
// fault and the registrations stay as they were. Without a loaded document it
// does nothing. The next load forgets the list.
//
// Unlike in browsers, an @property rule in an author style sheet wins over a
// registration of the same name.
func (p *Page) RegisterProperties(regs []onehtml.PropertyRegistration) error {
	if p.doc == nil || p.styles == nil {
		return nil
	}
	rules, err := propertyRules(regs)
	if err != nil {
		return err
	}
	sheet := onehtml.WithUserStylesheet(rules)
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
	return nil
}

// propertyRules writes registrations as the @property rules that stand for
// them, after checking that the style engine takes every one.
func propertyRules(regs []onehtml.PropertyRegistration) (string, error) {
	if len(regs) > maxRegisteredProperties {
		return "", fmt.Errorf("onerender: %d properties registered, the limit is %d", len(regs), maxRegisteredProperties)
	}
	refuse := func(name string) (string, error) {
		return "", fmt.Errorf("onerender: property %q cannot be registered", shortText(name, 80))
	}
	var b strings.Builder
	seen := make(map[string]bool, len(regs))
	for _, r := range regs {
		// Text that would leave its place in the rule is not a registration.
		if len(r.Name) < 3 || r.Name[:2] != "--" || seen[r.Name] || strings.ContainsAny(r.Name, " \t\r\n\f{};:\"'\\()/") ||
			strings.ContainsAny(r.Syntax, "{};\"\\\r\n\f") || strings.ContainsAny(r.InitialValue, "{};") {
			return refuse(r.Name)
		}
		seen[r.Name] = true
		syntax := r.Syntax
		if syntax == "" {
			syntax = "*"
		}
		inherits := "false"
		if r.Inherits {
			inherits = "true"
		}
		b.WriteString("@property " + r.Name + " { syntax: \"" + syntax + "\"; inherits: " + inherits + ";")
		if r.HasInitialValue || r.InitialValue != "" {
			b.WriteString(" initial-value: " + r.InitialValue + ";")
		}
		b.WriteString(" }\n")
	}
	rules := b.String()
	doc, err := onehtml.ParseBytes(nil)
	if err != nil {
		return "", err
	}
	taken := map[string]bool{}
	for _, r := range doc.Style(onehtml.WithUserStylesheet(rules)).Registrations() {
		taken[r.Name] = true
	}
	for _, r := range regs {
		if !taken[r.Name] {
			return refuse(r.Name)
		}
	}
	return rules, nil
}
