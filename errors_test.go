package onerender_test

import (
	"context"
	"errors"
	"image"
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
	_, surface := raster.Render(onerender.NewDisplayList(), 0, 0, raster.Options{})
	_, openList := raster.Render(open, 4, 4, raster.Options{})
	_, tooLarge := onerender.LoadFont(make([]byte, 64), onerender.FontLimits{MaxInputBytes: 8})
	_, badFont := onerender.LoadFont([]byte("not a font"), onerender.FontLimits{})
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, ctxErr := raster.RenderContext(cancelled, onerender.NewDisplayList(), 4, 4, raster.Options{})
	var facts error
	{
		p := onerender.NewPage(onerender.Options{})
		tr := p.Tree()
		root := tr.NewElement("div", onerender.NewStyle())
		tr.SetRoot(root)
		tr.AppendChild(root, tr.NewElement("p", onerender.NewStyle()))
		_, facts = accessibility.FromPage(p, accessibility.Options{MaxNodes: 1})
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

// The Context twins return the context's error and nothing else once it is done.
func TestContextTwinsStopOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := onerender.LoadFontContext(ctx, []byte("x"), onerender.FontLimits{}); !errors.Is(err, context.Canceled) {
		t.Errorf("LoadFontContext: %v", err)
	}
	var f onerender.Fonts
	if n, err := f.AddContext(ctx, []byte("x")); n != 0 || !errors.Is(err, context.Canceled) {
		t.Errorf("AddContext: %d, %v", n, err)
	}
	b := onerender.NewBuilder(onerender.Options{Width: 50, Height: 50})
	root, _ := b.AddRoot("html")
	b.SetProperty(root, "display", "block")
	if _, err := b.FlushContext(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("FlushContext: %v", err)
	}
	if _, err := b.Flush(); err != nil {
		t.Errorf("the flush after a cancel: %v", err)
	}
	p := onerender.NewPage(onerender.Options{Width: 50, Height: 50})
	if _, err := accessibility.FromPageContext(ctx, p, accessibility.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("FromPageContext: %v", err)
	}
	if err := raster.DrawContext(ctx, image.NewNRGBA(image.Rect(0, 0, 2, 2)), onerender.NewDisplayList(), raster.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("DrawContext: %v", err)
	}
	if err := raster.DrawRegionContext(ctx, image.NewNRGBA(image.Rect(0, 0, 2, 2)), image.Rect(0, 0, 1, 1), onerender.NewDisplayList(), raster.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("DrawRegionContext: %v", err)
	}
}
