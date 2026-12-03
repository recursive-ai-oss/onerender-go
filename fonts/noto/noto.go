// Package noto is every Noto Sans script font package in one import: the 29
// packages under fonts/noto, about 7 MB of font data in all.
//
// Importing it registers all of them in the process-wide registry that
// [onerender.NewRegisteredFonts] reads, so a program's main package writes
//
//	import _ "recursiveai.org/go/onerender/fonts/noto"
//
// to get every script. A program that needs a few scripts imports those
// packages instead, and a library that wants no global state builds its set
// with onerender.NewFonts(noto.Packages()...). The CJK and emoji fonts are
// separate modules because of their size.
package noto

import (
	"recursiveai.org/go/onerender"

	n_arabic "recursiveai.org/go/onerender/fonts/noto/arabic"
	n_armenian "recursiveai.org/go/onerender/fonts/noto/armenian"
	n_balinese "recursiveai.org/go/onerender/fonts/noto/balinese"
	n_bengali "recursiveai.org/go/onerender/fonts/noto/bengali"
	n_cherokee "recursiveai.org/go/onerender/fonts/noto/cherokee"
	n_devanagari "recursiveai.org/go/onerender/fonts/noto/devanagari"
	n_ethiopic "recursiveai.org/go/onerender/fonts/noto/ethiopic"
	n_georgian "recursiveai.org/go/onerender/fonts/noto/georgian"
	n_gujarati "recursiveai.org/go/onerender/fonts/noto/gujarati"
	n_gurmukhi "recursiveai.org/go/onerender/fonts/noto/gurmukhi"
	n_hebrew "recursiveai.org/go/onerender/fonts/noto/hebrew"
	n_javanese "recursiveai.org/go/onerender/fonts/noto/javanese"
	n_kannada "recursiveai.org/go/onerender/fonts/noto/kannada"
	n_khmer "recursiveai.org/go/onerender/fonts/noto/khmer"
	n_lao "recursiveai.org/go/onerender/fonts/noto/lao"
	n_malayalam "recursiveai.org/go/onerender/fonts/noto/malayalam"
	n_math "recursiveai.org/go/onerender/fonts/noto/math"
	n_mongolian "recursiveai.org/go/onerender/fonts/noto/mongolian"
	n_myanmar "recursiveai.org/go/onerender/fonts/noto/myanmar"
	n_nko "recursiveai.org/go/onerender/fonts/noto/nko"
	n_oriya "recursiveai.org/go/onerender/fonts/noto/oriya"
	n_sinhala "recursiveai.org/go/onerender/fonts/noto/sinhala"
	n_symbols "recursiveai.org/go/onerender/fonts/noto/symbols"
	n_syriac "recursiveai.org/go/onerender/fonts/noto/syriac"
	n_tamil "recursiveai.org/go/onerender/fonts/noto/tamil"
	n_telugu "recursiveai.org/go/onerender/fonts/noto/telugu"
	n_thaana "recursiveai.org/go/onerender/fonts/noto/thaana"
	n_thai "recursiveai.org/go/onerender/fonts/noto/thai"
	n_tibetan "recursiveai.org/go/onerender/fonts/noto/tibetan"
)

// Packages returns the font packages of every script, in the order of their
// names. It registers nothing: pass the result to [onerender.NewFonts] or
// [onerender.Fonts.AddPackage].
func Packages() []onerender.FontPackage {
	return []onerender.FontPackage{
		n_arabic.Package(),
		n_armenian.Package(),
		n_balinese.Package(),
		n_bengali.Package(),
		n_cherokee.Package(),
		n_devanagari.Package(),
		n_ethiopic.Package(),
		n_georgian.Package(),
		n_gujarati.Package(),
		n_gurmukhi.Package(),
		n_hebrew.Package(),
		n_javanese.Package(),
		n_kannada.Package(),
		n_khmer.Package(),
		n_lao.Package(),
		n_malayalam.Package(),
		n_math.Package(),
		n_mongolian.Package(),
		n_myanmar.Package(),
		n_nko.Package(),
		n_oriya.Package(),
		n_sinhala.Package(),
		n_symbols.Package(),
		n_syriac.Package(),
		n_tamil.Package(),
		n_telugu.Package(),
		n_thaana.Package(),
		n_thai.Package(),
		n_tibetan.Package(),
	}
}
