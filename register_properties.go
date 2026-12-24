package onerender

import (
	"fmt"
	"slices"

	"recursiveai.org/go/onehtml"
)

// maxRegisteredProperties bounds one call of [Page.RegisterProperties].
const maxRegisteredProperties = 4096

// RegisterProperties registers custom properties for the loaded document, as
// CSS.registerProperty does for a script (CSS Properties and Values API 1):
//
//	err := page.RegisterProperties([]onehtml.PropertyRegistration{
//		{Name: "--gap", Syntax: "<length>", InitialValue: "4px"},
//	})
//
// A registration made here wins over an @property rule of the same name. The
// list replaces the one given before; nil takes the registrations away. An
// empty Syntax is "*", any value. A list that holds a registration that is not
// valid, a name twice or more than 4096 entries is refused whole: the error,
// an [*onehtml.PropertyError] for a single fault, names it and the
// registrations stay as they were. Without a loaded document it does nothing.
// The next load forgets the list.
func (p *Page) RegisterProperties(regs []onehtml.PropertyRegistration) error {
	if p.doc == nil || p.styles == nil {
		return nil
	}
	if len(regs) > maxRegisteredProperties {
		return fmt.Errorf("onerender: %d properties registered, the limit is %d", len(regs), maxRegisteredProperties)
	}
	sheet, err := onehtml.WithRegisteredProperties(regs...)
	if err != nil {
		return err
	}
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
