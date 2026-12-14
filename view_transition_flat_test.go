package onerender

import "testing"

// An element with a view-transition-name is a grouping element: its used
// transform-style is flat even when preserve-3d is asked for (CSS Transforms 2
// section 8.2), so a child pushed back in depth stays in its plane.
func TestViewTransitionNameFlattens(t *testing.T) {
	html := func(extra string) string {
		return `<body style="margin:0;perspective:1000px"><div style="position:absolute;top:0;width:100px;height:100px;background:red;transform-style:preserve-3d;` + extra + `"><div style="position:absolute;top:0;left:0;width:100px;height:100px;background:green;transform:translateZ(-500px)"></div></div>`
	}
	anyPreserves := func(extra string) bool {
		p := newTestPage(t, html(extra), 400, 300)
		for i := range p.tree.nodes {
			if st := p.tree.nodes[i].style; st != nil && preserves3D(st) {
				return true
			}
		}
		return false
	}
	if !anyPreserves("") {
		t.Error("preserve-3d does not take effect on a plain element")
	}
	if anyPreserves("view-transition-name:target") {
		t.Error("a view-transition-name does not flatten preserve-3d")
	}
}
