package onerender_test

import (
	"fmt"
	"os"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// machine is a host whose installed colour emoji font is read from a file
// only when a page first shows an emoji.
type machine struct{}

func (machine) Family(string) [][]byte { return nil }
func (machine) Fallback(rune) []byte   { return nil }

func (machine) ColorEmojiFace() onerender.SystemFontFile {
	data, err := os.ReadFile("testdata/fonts/NotoColorEmoji-COLRv1-subset.ttf")
	if err != nil {
		return onerender.SystemFontFile{}
	}
	return onerender.SystemFontFile{Data: data}
}

// A character with emoji presentation takes the host's colour emoji face even
// when the author's font list is a text font; FontEmoji, from the
// font-variant-emoji property, can ask for the text form instead.
func ExampleColorEmojiFont() {
	for _, v := range []string{"normal", "text"} {
		fonts := exampleFonts()
		fonts.SetSystemFonts(machine{})
		doc, _ := onehtml.ParseBytes([]byte(`<meta charset=utf-8><body style="margin:0;font:20px 'Liberation Sans'"><p style="margin:0;font-variant-emoji:` + v + `">a😀</p>`))
		page := onerender.NewPage(onerender.Options{Width: 200, Height: 50, Fonts: fonts})
		_ = page.LoadDocument(doc)
		page.Layout()
		list := onerender.NewDisplayList()
		_ = page.Paint(list, onerender.PaintOptions{})
		for i := 0; i < list.Len(); i++ {
			if r := list.RunOf(i); r != nil {
				fmt.Printf("%s: %q in %s\n", v, r.Text, r.Face.Family)
			}
		}
	}
	// Output:
	// normal: "a" in liberation sans
	// normal: "😀" in noto color emoji
	// text: "a😀" in liberation sans
}
