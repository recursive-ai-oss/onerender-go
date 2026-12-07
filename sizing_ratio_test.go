package onerender

import "testing"

const svg20x50 = `data:image/svg+xml,%3Csvg%20xmlns='http://www.w3.org/2000/svg'%20width='20'%20height='50'%3E%3Crect%20width='20'%20height='50'%20fill='green'/%3E%3C/svg%3E`

// A declared ratio relates border boxes under box-sizing: border-box, so the
// padding is taken out of the converted size (CSS Sizing 4 section 5.1).
func TestReplacedRatioBorderBox(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><img id=a src="`+svg20x50+`" style="aspect-ratio:1;padding-right:80px;padding-bottom:50px;box-sizing:border-box"
><img id=b src="`+svg20x50+`" style="width:25px;aspect-ratio:1/4;box-sizing:border-box;border-left:15px solid green"
><img id=c src="`+svg20x50+`" style="width:10px;aspect-ratio:1/10;border-left:15px solid green"></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 100, 100)
	wantRect(t, p, "b", 100, 0, 25, 100)
	wantRect(t, p, "c", 125, 0, 25, 100)
}

// The first source of a picture that applies supplies the image of its img.
func TestPictureSource(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><picture><source srcset="`+svg20x50+`"><img id=a style="width:100px"></picture></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 100, 250)
}
