package onerender

import "math"

// underflowToPrevious draws the box a forced break starts a page with on
// the page before when its negative top margin lifts all of it above the
// top of its own page: margins after a forced break are kept (CSS
// Fragmentation 3 section 5.2), so the box lies that far above the start of
// the page, and browsers show it at the same distance above the page's
// start measured down from the end of the page before (observed in
// browsers). prev is the content of that earlier page, prevPB its page box,
// start where the page that holds the break resumes in the strip and
// startY the offset the content of that page has in its area.
func (pg *paginator) underflowToPrevious(prev *Fragment, prevPB *PageBox, strip *Fragment, start, startY float64) {
	if prev == nil {
		return
	}
	var lb *Box
	for _, bp := range pg.forcedOf[strip] {
		if math.Abs(bp.Start-start) < fragEps {
			lb = bp.lb
			break
		}
	}
	if lb == nil {
		return
	}
	type item struct {
		f      *Fragment
		ox, oy float64
		depth  int
	}
	stack := []item{{f: strip}}
	budget := 1 << 16
	maxDepth := pg.p.limits.MaxBoxDepth
	for len(stack) > 0 && budget > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for i := len(it.f.Children) - 1; i >= 0; i-- {
			budget--
			c := it.f.Children[i]
			if c.Kind != FragBox || c.Box == nil {
				continue
			}
			cx, cy := it.ox+c.X, it.oy+c.Y
			if c.Box == lb {
				// The margin after the break is kept whole, so the box's border
				// edge lies that far from the top of its page.
				m := c.Box.Style.Margin[EdgeTop].Resolve(strip.W)
				if c.H <= 0 || m >= 0 || m+c.H > fragEps {
					return
				}
				cc := copyFragment(c)
				cc.X = cx
				cc.Y = pg.blockSize(prevPB.Area) + m + startY - prev.Y
				cc.parent = prev
				prev.Children = append(prev.Children, cc)
				return
			}
			if it.depth < maxDepth {
				stack = append(stack, item{c, cx, cy, it.depth + 1})
			}
		}
	}
}
