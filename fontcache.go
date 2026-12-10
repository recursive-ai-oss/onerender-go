package onerender

import "sync"

// Cache returns a map a drawing backend may keep what it made from the
// face's glyphs in: the pictures of colour glyphs, say, so that a second
// frame draws them without making them again. It belongs to the face and
// lives as long as the face does; entries are the backend's to bound and to
// key so that they cannot collide with another backend's. A face made for a
// run with another palette or variation has a cache of its own. The map is
// safe for concurrent use. A zero FontFace, one not made by [Fonts], has
// none and the result is a fresh map each time.
func (f *FontFace) Cache() *sync.Map {
	if f == nil || f.drawn == nil {
		return new(sync.Map)
	}
	return f.drawn
}
