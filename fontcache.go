package onerender

import (
	"sync"

	"recursiveai.org/go/onerender/internal/facecache"
)

// The raster package keeps what it makes from a face's glyphs (the pictures of
// colour glyphs, so that a second frame draws them without making them again)
// in a map that belongs to the face and lives as long as it does. A face made
// for a run with another palette or variation has a cache of its own. The map
// is not part of the API: no other backend can collide with its keys.
func init() {
	facecache.Of = func(face any) *sync.Map {
		if f, ok := face.(*FontFace); ok && f != nil && f.drawn != nil {
			return f.drawn
		}
		return new(sync.Map)
	}
}
