package onerender

// fadeNatural returns the natural size of a cross-fade() (CSS Images 4
// section 2.6.2): the mean of the natural sizes of its images weighted by
// their shares. An image without a natural size (a gradient, a colour or an
// unreadable file) takes no part; when none has one, the size is the default
// object size, 300 by 150 px.
func (p *Page) fadeNatural(cf *CrossFade) (w, h float64) {
	if sw, sh, ok := p.fadeSize(cf, 0); ok {
		return sw, sh
	}
	return 300, 150
}

// maxFadeDepth bounds how deep cross-fade() functions nest when sizing one.
const maxFadeDepth = 8

func (p *Page) fadeSize(cf *CrossFade, depth int) (w, h float64, ok bool) {
	if cf == nil || depth > maxFadeDepth {
		return 0, 0, false
	}
	var sw, sh, sum float64
	for i, im := range cf.Images {
		wt := cf.Weights[i]
		if !(wt > 0) {
			continue
		}
		var iw, ih float64
		switch {
		case im.Fade != nil:
			var good bool
			if iw, ih, good = p.fadeSize(im.Fade, depth+1); !good {
				continue
			}
		case im.URL != "":
			_, nat, loaded := p.imageNamed(im.URL, false)
			if !loaded || !nat.complete() || nat.empty {
				continue
			}
			iw, ih = nat.w, nat.h
			if im.Density > 0 {
				iw, ih = iw/im.Density, ih/im.Density
			}
		default:
			continue
		}
		sw += wt * iw
		sh += wt * ih
		sum += wt
	}
	if !(sum > 0) {
		return 0, 0, false
	}
	return sw / sum, sh / sum, true
}
