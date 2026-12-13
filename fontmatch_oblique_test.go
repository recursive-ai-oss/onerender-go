package onerender

import "testing"

// A request for oblique does not fall back to a web font face labelled
// italic while a normal face exists, but an italic request still takes an
// oblique face (CSS Fonts 4 section 5.2).
func TestObliqueRequestAvoidsItalicWebFace(t *testing.T) {
	face := func(st FontStyle) *FontFace {
		return &FontFace{style: st, webFont: true, sMin: 100, sMax: 100, wMin: 400, wMax: 400, oMin: defaultOblique, oMax: defaultOblique}
	}
	normal, italic, oblique := face(FontStyleNormal), face(FontStyleItalic), face(FontStyleOblique)
	if got := matchFaceAngle([]*FontFace{normal, italic}, 400, FontStyleOblique, defaultOblique, 100, false); got != normal {
		t.Errorf("oblique among normal and italic took the %v face", got.style)
	}
	if got := matchFaceAngle([]*FontFace{normal, oblique}, 400, FontStyleItalic, defaultOblique, 100, false); got != oblique {
		t.Errorf("italic among normal and oblique took the %v face", got.style)
	}
	if got := matchFaceAngle([]*FontFace{italic, italic}, 400, FontStyleOblique, defaultOblique, 100, false); got != italic {
		t.Errorf("oblique among italic faces took the %v face", got.style)
	}
}
