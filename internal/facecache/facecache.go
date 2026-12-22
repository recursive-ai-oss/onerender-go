// Package facecache lets the raster package keep what it makes from a font
// face's glyphs on the face, without the root package exposing the map.
package facecache

import "sync"

// Of returns the cache of a face, given as the root package's *FontFace. The
// root package sets it when it is initialised. A face that has none gets a
// fresh map each call.
var Of func(face any) *sync.Map

// Map returns the cache of face.
func Map(face any) *sync.Map {
	if Of == nil {
		return new(sync.Map)
	}
	return Of(face)
}
