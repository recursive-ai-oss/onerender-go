package onerender

import (
	"bytes"
	"io"
	"math"
	"recursiveai.org/go/onehtml"
	"strconv"
	"time"
)

// The file input (HTML Standard section 4.10.5.1.18). The page opens no
// files and shows no dialog: a click, or Enter or Space on the focused
// control, asks the host's chooser for files, and the control then shows the
// choice and fires input and change.

// File is a file the host chose for a file input.
type File struct {
	// Name is the file's name without its directory.
	Name string
	// Type is its media type, "" when unknown.
	Type string
	// Size is its length in bytes.
	Size int64
	// LastModified is when it was last changed; the zero time when unknown.
	LastModified time.Time
	// RelativePath is what File.webkitRelativePath reports for a file picked
	// from a folder (a webkitdirectory input): the folder's own name first,
	// "/" between names, ending in the file name ("photos/2024/a.jpg"). A
	// submitted form carries it as the file's name. A path that is rooted,
	// holds a backslash, an empty segment or a "." or ".." segment, or does not
	// end in Name, is ignored, and the file is kept as an ordinary one. It is
	// empty for an ordinary pick.
	RelativePath string
	// Data is the content, when the host wants the page to keep it for
	// whoever reads the form. It may be nil. Open wins over it when both are
	// set.
	Data []byte
	// Open, when set, opens the content for reading: a lazy source for a file
	// too large to hold in memory. The page never calls it; whoever reads the
	// form (a host carrying out a [FormSubmission]) does, through
	// [File.Reader], and closes what it gets.
	Open func() (io.ReadCloser, error)
}

// Reader opens the file's content: through Open when it is set, otherwise
// over Data (empty when Data is nil). The caller closes the reader.
func (f File) Reader() (io.ReadCloser, error) {
	if f.Open != nil {
		return f.Open()
	}
	return io.NopCloser(bytes.NewReader(f.Data)), nil
}

// FileRequest is what a file input asks the host for.
type FileRequest struct {
	// Input is the file input that asked.
	Input NodeID
	// Accept lists the values of the accept attribute: extensions with a
	// leading dot (".png"), media types ("image/png") and wildcards
	// ("image/*"), lower-cased, in order. It is empty when the attribute is
	// absent or empty.
	Accept []string
	// Multiple is true when the input takes more than one file.
	Multiple bool
	// Directory is true when the input asks for a directory (the
	// webkitdirectory attribute).
	Directory bool
}

// FileChooser supplies the files for a file input. It is called inside the
// call that clicked or keyed the control, so it may block on the host's
// dialog. Returning no files, or an error, is a canceled choice: the control
// keeps what it had and fires a cancel event.
type FileChooser func(FileRequest) ([]File, error)

// SetFileChooser sets the host's file chooser. Without one a file input shows
// no way to choose and a click does nothing. A nil chooser removes it.
func (p *Page) SetFileChooser(fn FileChooser) { p.formsOf().chooser = fn }

// validRelativePath reports whether a folder pick's relative path is one the
// page accepts for a file named name.
func validRelativePath(rel, name string) bool {
	if rel == "" || rel[0] == '/' {
		return false
	}
	last := 0
	for i := 0; i <= len(rel); i++ {
		if i < len(rel) && rel[i] == '\\' {
			return false
		}
		if i == len(rel) || rel[i] == '/' {
			seg := rel[last:i]
			if seg == "" || seg == "." || seg == ".." {
				return false
			}
			last = i + 1
		}
	}
	return name == "" || rel[len(rel)-len(name):] == name && (len(rel) == len(name) || rel[len(rel)-len(name)-1] == '/')
}

// Files returns the files a file input holds, in the order they were chosen;
// nil for an input with none or for any other element. The slice is a copy.
func (p *Page) Files(id NodeID) []File {
	p.refreshControls()
	c := p.control(id)
	if c == nil || c.kind != ckFile {
		return nil
	}
	return append([]File(nil), c.files...)
}

// SetFiles gives a file input its files, as a drop of files from the host
// would, and fires input and change when the choice differs. An input without
// the multiple attribute keeps only the first file. It does nothing for other
// elements or a disabled input, and returns false for them; it returns true
// otherwise, also when the files equal the old choice.
func (p *Page) SetFiles(id NodeID, files []File) bool {
	p.refreshControls()
	c := p.control(id)
	if c == nil || c.kind != ckFile || p.Disabled(id) {
		return false
	}
	p.chooseFilesFrom(id, c, files)
	return true
}

// CancelFileChooser reports that the host's file chooser for a file input was
// dismissed without a choice, as a chooser that returns no files does: the
// input keeps its files and a cancel event fires at it, bubbling and not
// cancelable (HTML Standard section 4.10.5.1.18). A host that shows its
// dialog without blocking the page calls it when the dialog closes empty. It
// does nothing and returns false for other elements or a disabled input.
func (p *Page) CancelFileChooser(id NodeID) bool {
	p.refreshControls()
	c := p.control(id)
	if c == nil || c.kind != ckFile || p.Disabled(id) {
		return false
	}
	p.dispatchTrusted(id, "cancel", true, false, nil)
	return true
}

func sameFiles(a, b []File) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || a[i].RelativePath != b[i].RelativePath || a[i].Size != b[i].Size || a[i].Type != b[i].Type || !a[i].LastModified.Equal(b[i].LastModified) {
			return false
		}
	}
	return true
}

// fileAccept splits an accept attribute into its tokens.
func fileAccept(v string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(v); i++ {
		if i == len(v) || v[i] == ',' {
			if tok := asciiLower(trimHTMLSpace(v[start:i])); tok != "" {
				out = append(out, tok)
			}
			start = i + 1
		}
	}
	return out
}

// chooseFiles asks the host for files and shows its answer.
func (p *Page) chooseFiles(id NodeID, c *ctl) {
	fn := p.formsOf().chooser
	if fn == nil {
		return
	}
	t := p.tree
	req := FileRequest{Input: id, Multiple: t.attrBool(id, "multiple"), Directory: t.attrBool(id, "webkitdirectory")}
	if v, ok := t.Attr(id, "accept"); ok {
		req.Accept = fileAccept(v)
	}
	files, err := fn(req)
	if err != nil || len(files) == 0 {
		p.CancelFileChooser(id)
		return
	}
	p.chooseFilesFrom(id, c, files)
}

func (p *Page) chooseFilesFrom(id NodeID, c *ctl, files []File) {
	dir := p.tree.attrBool(id, "webkitdirectory")
	// A folder pick keeps every file below the folder, with or without
	// multiple (the host answers with the whole folder).
	if !dir && !p.tree.attrBool(id, "multiple") && len(files) > 1 {
		files = files[:1]
	}
	files = append([]File(nil), files...)
	for i := range files {
		if !validRelativePath(files[i].RelativePath, files[i].Name) {
			files[i].RelativePath = ""
		}
	}
	same := sameFiles(files, c.files)
	c.files = files
	p.fileChanged(id, c)
	if !same {
		p.dispatchTrusted(id, "input", true, false, nil)
		p.dispatchTrusted(id, "change", true, false, nil)
	}
}

// fileChanged brings the value and the face of a file input up to date.
func (p *Page) fileChanged(id NodeID, c *ctl) {
	c.value = ""
	if len(c.files) > 0 {
		// The value never reveals a directory (HTML Standard section
		// 4.10.5.1.18, "fakepath").
		c.value = `C:\fakepath\` + c.files[0].Name
	}
	p.refreshControl(id, c)
	p.tree.mark(id, dirtyAttrs)
}

// fileLabel is what the control says beside its button.
func (c *ctl) fileLabel() string {
	switch len(c.files) {
	case 0:
		return "No file chosen"
	case 1:
		return c.files[0].Name
	}
	return strconv.Itoa(len(c.files)) + " files"
}

const fileButtonText = "Choose File"

// fileButtonStyle is the look of the button of a file input.
func fileButtonStyle(parent *Style, disabled bool) *Style {
	s := inheritedStyle(parent)
	s.Display = DisplayInlineBlock
	s.BackgroundColor = rgb8(239, 239, 239)
	if disabled {
		s.BackgroundColor = rgba8(239, 239, 239, 0.3)
		s.Color = rgba8(16, 16, 16, 0.3)
	}
	setBorderAll(s, 1, BorderSolid, nil)
	for i := range s.BorderColor {
		s.BorderColor[i] = rgb8(118, 118, 118)
		if disabled {
			s.BorderColor[i] = rgba8(118, 118, 118, 0.3)
		}
	}
	for i := range s.BorderRadius {
		s.BorderRadius[i] = [2]Length{PxLength(3), PxLength(3)}
	}
	s.Padding = [4]Length{PxLength(2), PxLength(7), PxLength(2), PxLength(7)}
	s.Margin[EdgeRight] = PxLength(4)
	return s
}

// syncFileFace keeps the button and the label of a file input.
func (p *Page) syncFileFace(id NodeID, c *ctl) {
	t := p.tree
	st := t.nodes[id].style
	if st == nil {
		return
	}
	bs := p.fileButtonFor(id, st)
	btn := fileButtonText
	if p.tree.attrBool(id, "multiple") {
		btn = fileButtonText + "s"
	}
	if c.kidPH == NoNode || !t.valid(c.kidPH) {
		c.kidPH = t.newElem("span", bs)
		t.nodes[c.kidPH].synth = true
		c.kidPHT = t.newTxt(btn)
		t.nodes[c.kidPHT].synth = true
		t.AppendChild(c.kidPH, c.kidPHT)
		t.InsertBefore(id, c.kidPH, t.FirstChild(id))
	} else {
		t.SetStyle(c.kidPH, bs)
	}
	p.setSynthText(id, c, c.fileLabel())
	_, _, _ = st, bs, c
	line, _, _ := p.lineBox(st)
	_ = line
	// Chrome gives a file input a width that does not depend on its label.
	c.autoW = 18.92 * st.FontSize
	if p.opts.FormTheme == FormThemeIOS {
		// Safari on iOS: 23.5 em at every font size.
		c.autoW = 23.5 * st.FontSize
	}
	c.autoH = 0
}

// fileButtonFor is the style of a file input's button: the user-agent look,
// with what an author rule for ::file-selector-button declares laid over it
// (the pieces of the look the rule leaves alone stay).
func (p *Page) fileButtonFor(id NodeID, parent *Style) *Style {
	dis := p.Disabled(id)
	bs := fileButtonStyle(parent, dis)
	if p.opts.FormTheme == FormThemeIOS {
		p.iosFileButton(bs, parent, dis)
	}
	z, dpr := parent.effZoom(), p.opts.DevicePixelRatio
	if z != 1 {
		// The look is that of an unzoomed button, zoomed with the input.
		for i := 0; i < 4; i++ {
			bs.Padding[i], bs.Margin[i] = bs.Padding[i].zoomed(z), bs.Margin[i].zoomed(z)
			bs.BorderWidth[i] = snapBorder(float64(bs.BorderWidth[i]*z), dpr)
			for j := 0; j < 2; j++ {
				bs.BorderRadius[i][j] = bs.BorderRadius[i][j].zoomed(z)
			}
		}
	}
	n := p.DOMNode(id)
	if !n.Valid() || p.styles == nil {
		return bs
	}
	cs := p.styles.PseudoStyle(n, "file-selector-button")
	if cs == nil || !hasAuthorDecl(cs) {
		return bs
	}
	decl := map[string]bool{}
	for _, d := range cs.DeclaredProperties() {
		if src, ok := cs.Source(d); ok && src.Origin == onehtml.OriginAuthor {
			decl[d] = true
		}
	}
	res := ComputedFrom(cs, dpr)
	applyZoom(res, float64(zoomOf(cs.Get("zoom"))*z), dpr)
	res.Display = DisplayInlineBlock
	if !decl["background-color"] {
		res.BackgroundColor = bs.BackgroundColor
	}
	if !decl["color"] && dis {
		res.Color = bs.Color
	}
	for i, side := range [...]string{"top", "right", "bottom", "left"} {
		if !decl["border-"+side+"-width"] {
			res.BorderWidth[i] = bs.BorderWidth[i]
		}
		if !decl["border-"+side+"-style"] {
			res.BorderStyle[i] = bs.BorderStyle[i]
		}
		if !decl["border-"+side+"-color"] {
			res.BorderColor[i] = bs.BorderColor[i]
		}
		if !decl["padding-"+side] {
			res.Padding[i] = bs.Padding[i]
		}
	}
	if !decl["margin-right"] {
		res.Margin[EdgeRight] = bs.Margin[EdgeRight]
	}
	if !decl["border-top-left-radius"] && !decl["border-top-right-radius"] && !decl["border-bottom-right-radius"] && !decl["border-bottom-left-radius"] {
		res.BorderRadius = bs.BorderRadius
	}
	return res
}

// iosFileButton gives the button of a file input the look of Safari on iOS: a
// grey pill 20 px high with a transparent 1 px border, as the other buttons of
// the iOS theme.
func (p *Page) iosFileButton(bs, parent *Style, disabled bool) {
	dark := usedDarkScheme(parent.ColorScheme, p.opts.DarkScheme)
	face, off := rgb8(0xe9, 0xe9, 0xea), rgb8(0xf6, 0xf6, 0xf7)
	if dark {
		face, off = rgb8(0x26, 0x26, 0x29), rgb8(0x0f, 0x0f, 0x10)
	}
	bs.BackgroundColor = face
	if disabled {
		bs.BackgroundColor = off
	}
	setBorderAll(bs, 1, BorderSolid, nil)
	for i := range bs.BorderColor {
		bs.BorderColor[i] = Color{}
	}
	for i := range bs.BorderRadius {
		bs.BorderRadius[i] = [2]Length{PxLength(999), PxLength(999)}
	}
	line, _, _ := p.lineBox(parent)
	k := parent.FontSize / 11 // the pill is 20/11 of the font size high
	pad := math.Max(0, (20*k-2-line)/2)
	bs.Padding = [4]Length{PxLength(pad), PxLength(11 * k), PxLength(pad), PxLength(11 * k)}
}
