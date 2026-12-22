package onerender

import (
	"math"
	"sync"
	"sync/atomic"

	"recursiveai.org/go/onefont"
)

// aspectMetrics is the number of font-size-adjust metrics, none included.
const aspectMetrics = 6

// faceCache holds what is read or made from a face the first time it is asked
// for. Pages used on different goroutines share faces, so every part of it is
// safe for concurrent use, and each value depends on the face alone, never on
// who asked first. A FontFace value has a cache of its own: see clone. A face
// built by hand has none and works everything out again each time.
type faceCache struct {
	key     atomic.Uint64                // FaceKey; 0 until computed
	aspects [aspectMetrics]atomic.Uint64 // the measured value: its bits, plus one so that 0 means not yet measured

	gsubOnce sync.Once
	gsubTags map[string]bool

	mu          sync.Mutex // guards the maps below
	halt, haltU map[rune]float64
	insts       map[string]onefont.Font
}

// clone returns a copy of the face for the caller to change. What is cached for
// one face need not hold for the other, so the copy starts with nothing cached.
// The colour tables and the drawing backends' cache are still shared.
func (ff *FontFace) clone() *FontFace {
	v := *ff
	v.cache = new(faceCache)
	return &v
}

func (c *faceCache) aspect(metric FontSizeAdjustMetric, measure func(FontSizeAdjustMetric) float64) float64 {
	if c == nil {
		return measure(metric)
	}
	if b := c.aspects[metric].Load(); b != 0 {
		return math.Float64frombits(b - 1)
	}
	v := measure(metric)
	c.aspects[metric].Store(math.Float64bits(v) + 1)
	return v
}

// trim returns the value measure gives for r, remembered in the map m picks.
// The map is emptied when it grows past a few hundred characters.
func (c *faceCache) trim(m func(*faceCache) *map[rune]float64, r rune, measure func(rune) float64) float64 {
	if c == nil {
		return measure(r)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cached := m(c)
	if v, ok := (*cached)[r]; ok {
		return v
	}
	v := measure(r)
	if *cached == nil || len(*cached) > 256 {
		*cached = map[rune]float64{}
	}
	(*cached)[r] = v
	return v
}

// instance returns the variation instance named by key, made by build the first
// time.
func (c *faceCache) instance(key string, build func() onefont.Font) onefont.Font {
	if c == nil {
		return build()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if f, ok := c.insts[key]; ok {
		return f
	}
	f := build()
	if c.insts == nil || len(c.insts) > 256 {
		c.insts = map[string]onefont.Font{}
	}
	c.insts[key] = f
	return f
}
