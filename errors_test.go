package onerender_test

import (
	"context"
	"errors"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/accessibility"
	"recursiveai.org/go/onerender/raster"
)

// Every sentinel of the module, what each one matches and what it must not.
// One limit value serves every package, so a caller can treat all limit
// errors alike.
func TestSentinelTaxonomy(t *testing.T) {
	// Real errors from the operations that return them.
	l := onerender.NewDisplayList()
	var scopeLimit error
	for i := 1; scopeLimit == nil; i++ {
		scopeLimit = l.PushGroup(onerender.ItemID(i), 1, onerender.BlendNormal)
	}
	badPop := onerender.NewDisplayList().PopClip()
	badID := onerender.NewDisplayList()
	_ = badID.FillRect(1, onerender.Rect{W: 1, H: 1}, onerender.SolidPaint(onerender.Color{A: 1}))
	dupID := badID.FillRect(1, onerender.Rect{W: 1, H: 1}, onerender.SolidPaint(onerender.Color{A: 1}))
	badRange := onerender.NewDisplayList().FillRect(1, onerender.Rect{W: 1e12, H: 1}, onerender.SolidPaint(onerender.Color{A: 1}))
	open := onerender.NewDisplayList()
	_ = open.PushGroup(1, 1, onerender.BlendNormal)
	_, surface := raster.Render(onerender.NewDisplayList(), 0, 0, nil)
	_, openList := raster.Render(open, 4, 4, nil)
	_, tooLarge := onerender.LoadFont(make([]byte, 64), onerender.FontLimits{MaxInputBytes: 8})
	_, badFont := onerender.LoadFont([]byte("not a font"), onerender.FontLimits{})
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, ctxErr := raster.RenderContext(cancelled, onerender.NewDisplayList(), 4, 4, nil)
	var facts error
	{
		p := onerender.NewPage(onerender.Options{})
		tr := p.Tree()
		root := tr.NewElement("div", onerender.NewStyle())
		tr.SetRoot(root)
		tr.AppendChild(root, tr.NewElement("p", onerender.NewStyle()))
		_, facts = accessibility.FromPage(p, &accessibility.Options{MaxNodes: 1})
	}

	cases := []struct {
		name string
		err  error
		is   []error
		not  []error
	}{
		{"ErrLimit", onerender.ErrLimit, []error{onerender.ErrLimit, raster.ErrLimit, accessibility.ErrLimit}, []error{onerender.ErrInvalidArgument}},
		{"raster.ErrLimit", raster.ErrLimit, []error{onerender.ErrLimit}, []error{raster.ErrList, raster.ErrInternal}},
		{"accessibility.ErrLimit", accessibility.ErrLimit, []error{onerender.ErrLimit}, nil},
		{"ErrTreeLimit", onerender.ErrTreeLimit, []error{onerender.ErrLimit}, []error{onerender.ErrBadNode}},
		{"ErrTooManyFaces", onerender.ErrTooManyFaces, []error{onerender.ErrLimit}, []error{onerender.ErrNoFonts}},
		{"font input too large", tooLarge, []error{onerender.ErrLimit}, []error{onerender.ErrInvalidArgument}},
		{"font limit exceeded", &onerender.FontLoadError{Status: onerender.FontLimitExceeded}, []error{onerender.ErrLimit}, nil},
		{"font invalid", badFont, nil, []error{onerender.ErrLimit}},
		{"list scope limit", scopeLimit, []error{onerender.ErrLimit}, []error{onerender.ErrListUnclosed, onerender.ErrListStructure}},
		{"list pop without push", badPop, []error{onerender.ErrListMismatch}, []error{onerender.ErrLimit}},
		{"list duplicate id", dupID, []error{onerender.ErrListID}, []error{onerender.ErrLimit}},
		{"list coordinate range", badRange, []error{onerender.ErrListRange}, []error{onerender.ErrLimit}},
		{"ErrListUnclosed", onerender.ErrListUnclosed, nil, []error{onerender.ErrLimit}},
		{"ErrListStructure", onerender.ErrListStructure, nil, []error{onerender.ErrLimit}},
		{"ErrListPatchTarget", onerender.ErrListPatchTarget, nil, []error{onerender.ErrLimit}},
		{"raster empty surface", surface, []error{raster.ErrLimit, onerender.ErrLimit}, []error{raster.ErrList}},
		{"raster open list", openList, []error{raster.ErrList}, []error{raster.ErrLimit, raster.ErrInternal}},
		{"raster.ErrInternal", raster.ErrInternal, nil, []error{raster.ErrList, raster.ErrLimit}},
		{"raster cancelled", ctxErr, []error{context.Canceled}, []error{onerender.ErrLimit}},
		{"accessibility node limit", facts, []error{accessibility.ErrLimit, onerender.ErrLimit}, nil},
		{"ErrInvalidArgument", onerender.ErrInvalidArgument, nil, []error{onerender.ErrLimit}},
		{"ErrBadNode", onerender.ErrBadNode, nil, []error{onerender.ErrLimit}},
		{"ErrNoRoot", onerender.ErrNoRoot, nil, []error{onerender.ErrLimit}},
	}
	for _, c := range cases {
		if c.err == nil {
			t.Errorf("%s: the operation returned no error", c.name)
			continue
		}
		if c.err.Error() == "" {
			t.Errorf("%s: empty message", c.name)
		}
		for _, target := range c.is {
			if !errors.Is(c.err, target) {
				t.Errorf("%s: %v does not match %v", c.name, c.err, target)
			}
		}
		for _, target := range c.not {
			if errors.Is(c.err, target) {
				t.Errorf("%s: %v matches %v", c.name, c.err, target)
			}
		}
	}
}
