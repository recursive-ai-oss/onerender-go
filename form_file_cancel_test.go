package onerender

import "testing"

func TestCancelFileChooser(t *testing.T) {
	p := newTestPage(t, `<body><input type="file" id="f"><input type="file" id="d" disabled><div id="x"></div></body>`, 300, 100)
	f, d, x := byID(t, p, "f"), byID(t, p, "d"), byID(t, p, "x")
	var got []string
	for _, typ := range []string{"cancel", "change", "input"} {
		p.AddEventListener(NodeDocument, typ, func(e *Event) { got = append(got, e.Type+"@"+p.Tree().Tag(e.Target)) }, ListenerOptions{})
	}
	p.SetFiles(f, []File{{Name: "a.txt", Size: 3}})
	got = nil
	p.CancelFileChooser(f)
	p.CancelFileChooser(d) // disabled
	p.CancelFileChooser(x) // not a file input
	if len(got) != 1 || got[0] != "cancel@input" {
		t.Errorf("events %v, want one cancel at the file input", got)
	}
	if fs := p.Files(f); len(fs) != 1 || fs[0].Name != "a.txt" {
		t.Errorf("files after cancel: %v", fs)
	}
}
