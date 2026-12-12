package onerender

import "testing"

// A folder pick keeps every file with or without multiple, and a valid
// relative path becomes the filename a submitted form carries.
func TestFolderPick(t *testing.T) {
	p := newTestPage(t, `<body><form id=f action=/go><input id=d type=file name=up webkitdirectory><input id=go type=submit></form>`, 300, 200)
	d := byID(t, p, "d")
	var req FileRequest
	p.SetFileChooser(func(r FileRequest) ([]File, error) {
		req = r
		return []File{
			{Name: "a.jpg", Size: 1, RelativePath: "photos/2024/a.jpg"},
			{Name: "b.txt", Size: 2, RelativePath: "photos/b.txt"},
			{Name: "c.txt", Size: 3, RelativePath: "/etc/c.txt"},
			{Name: "d.txt", Size: 4, RelativePath: "photos/../d.txt"},
			{Name: "e.txt", Size: 5, RelativePath: "photos\\e.txt"},
			{Name: "f.txt", Size: 6, RelativePath: "photos/other.txt"},
		}, nil
	})
	p.Activate(d)
	if !req.Directory || req.Multiple {
		t.Fatalf("request %+v", req)
	}
	files := p.Files(d)
	if len(files) != 6 {
		t.Fatalf("%d files kept", len(files))
	}
	want := []string{"photos/2024/a.jpg", "photos/b.txt", "", "", "", ""}
	for i, f := range files {
		if f.RelativePath != want[i] {
			t.Errorf("file %d relative path %q, want %q", i, f.RelativePath, want[i])
		}
	}
	var got FormSubmission
	p.SetSubmitHandler(func(s FormSubmission) { got = s })
	p.Activate(byID(t, p, "go"))
	var names []string
	for _, e := range got.Entries {
		if e.File != nil {
			names = append(names, e.File.Name)
		}
	}
	if got, w := fmtLog(names), "photos/2024/a.jpg photos/b.txt c.txt d.txt e.txt f.txt"; got != w {
		t.Fatalf("submitted names %q, want %q", got, w)
	}
}
