package accessibility_test

import (
	"testing"

	"recursiveai.org/go/onerender/accessibility"
)

// A Go string is UTF-8, so a document with no declared charset keeps its text
// (HTML Standard 13.2.3.1: the encoding is certain).
func TestFromHTMLNonASCIIWithoutCharset(t *testing.T) {
	f, err := accessibility.FromHTML(`<p>é ü 漢字 ✓</p>`, "", accessibility.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range f.Nodes {
		if n.Kind == accessibility.KindText && n.Text == "é ü 漢字 ✓" {
			return
		}
	}
	t.Errorf("no text node with the document text")
}
