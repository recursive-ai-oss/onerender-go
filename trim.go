package onerender

// TrimMemory gives back what a page keeps only to make its next layout
// cheaper: the spare child lists, glyph runs and scratch buffers of the
// fragment pool, the shaped-run cache and the earlier of the two layouts each box remembers. It
// changes no result; the next layout of a changed page may allocate again
// where it would have reused them. Call it when a page goes idle, for
// instance when its window is hidden. It must not run during a layout.
func (p *Page) TrimMemory() {
	if p.inLayout {
		return
	}
	if p.rootBox != nil {
		stack := []*Box{p.rootBox}
		for len(stack) > 0 {
			b := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			b.cache2 = nil
			stack = append(stack, b.Children...)
			if m := b.cd().marker; m != nil {
				stack = append(stack, m)
			}
		}
	}
	// The shaped-run cache only saves shaping the same text again.
	p.ts.memo, p.ts.memoGlyphs = nil, 0
	pl := &p.fpool
	pl.kids = [32][][]*Fragment{}
	pl.runs, pl.scrs, pl.bfcs, pl.poss, pl.ints = nil, nil, nil, nil, nil
}
