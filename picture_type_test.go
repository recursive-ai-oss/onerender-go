package onerender

import (
	"strconv"
	"testing"
)

// A source whose type is not a format the library draws is passed over.
func TestPictureSourceType(t *testing.T) {
	types := []struct {
		ty    string
		taken bool
	}{
		{"image/png", true}, {"IMAGE/PNG", true}, {" image/png ", true}, {"image/apng", true}, {"image/jpeg", true}, {"image/jpg", true},
		{"image/pjpeg", true}, {"image/x-png", true}, {"image/gif", true}, {"image/webp", true}, {"image/svg+xml", true}, {"image/bmp", true},
		{"image/x-icon", true}, {"image/vnd.microsoft.icon", true}, {"image/png;x=y", true}, {"image/png; codecs=a", true}, {"", true}, {" ", true},
		{"image/avif", false}, {"image/jxl", false}, {"image/svg", false}, {"image/x-bmp", false}, {"image/x-ms-bmp", false}, {"image/tiff", false},
		{"image/heic", false}, {"image/", false}, {"image/foo", false}, {"text/plain", false}, {";x=y", false},
	}
	html := ""
	for i, c := range types {
		html += `<picture><source srcset=s.png type="` + c.ty + `"><img id=i` + strconv.Itoa(i) + ` src=f.png></picture>`
	}
	h := &imageHost{png: testPicture(t, 4, 2), late: map[string]bool{}}
	p, _ := h.page(t, html)
	p.Frame()
	for i, c := range types {
		want := "f.png"
		if c.taken {
			want = "s.png"
		}
		if s, _ := p.ImageState(byID(t, p, "i"+strconv.Itoa(i))); s.CurrentSrc != "http://kit.invalid/"+want {
			t.Errorf("type %q: %q, want %q", c.ty, s.CurrentSrc, want)
		}
	}
}
