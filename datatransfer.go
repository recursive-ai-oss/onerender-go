package onerender

// DataTransfer is the data of a clipboard or drag-and-drop operation (HTML
// Standard section 6.11.3, the DataTransfer interface). The drag data store
// holds an ordered list of formats with string data, and a list of files.
//
// A host builds one with [NewDataTransfer] for [Page.BeginExternalDrag] and
// fills it with [DataTransfer.SetData] and [DataTransfer.AddFile]. Listeners
// receive one in [Event.DataTransfer]: for drag events, for the clipboard
// events copy, cut and paste, and for a beforeinput event whose text comes
// from a data transfer.
//
// The store has a mode, as the standard describes: read/write while a host
// builds it or a copy or cut listener fills it, read-only for a paste and a
// drop, and protected for every drag event but drop. In the protected mode
// [DataTransfer.Types] shows what is coming but [DataTransfer.Data] and
// [DataTransfer.Files] return nothing; in the read-only mode setting and
// clearing do nothing.
type DataTransfer struct {
	items []xferItem
	files []File
	mode  dtMode
	// dropEffect is the operation a drag event's listener asks for; see
	// [DataTransfer.DropEffect].
	dropEffect string
	// effectAllowed is what the source of a drag allows; see
	// [DataTransfer.EffectAllowed].
	effectAllowed string
	maxFiles      int
	// preferMove makes "move" the effect a drag starts with: text dragged from
	// a place where it can be edited.
	preferMove bool
}

type xferItem struct{ format, data string }

type dtMode uint8

const (
	dtReadWrite dtMode = iota
	dtReadOnly
	dtProtected
)

// NewDataTransfer returns an empty read/write data store with EffectAllowed
// "uninitialized" and DropEffect "none". It keeps at most the default
// [Limits].MaxDataTransferFiles files; use [Page.NewDataTransfer] to take the
// page's limit.
func NewDataTransfer() *DataTransfer {
	return &DataTransfer{dropEffect: "none", effectAllowed: "uninitialized"}
}

// NewDataTransfer returns an empty read/write data store like the package
// function, bounded by the page's [Limits].MaxDataTransferFiles.
func (p *Page) NewDataTransfer() *DataTransfer {
	d := NewDataTransfer()
	d.maxFiles = p.limits.MaxDataTransferFiles
	return d
}

// fileLimit is the most files the store keeps.
func (d *DataTransfer) fileLimit() int {
	if d.maxFiles > 0 {
		return d.maxFiles
	}
	return defaultMaxDataTransferFiles
}

// xferFormat normalises a format as the standard asks: ASCII lower case, with
// the legacy names "text" and "url" mapped to their media types.
func xferFormat(f string) string {
	b := []byte(f)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	switch s := string(b); s {
	case "text":
		return "text/plain"
	case "url":
		return "text/uri-list"
	default:
		return s
	}
}

// SetData stores data under a format, replacing what the format held and
// keeping its position in the list. The format is folded to ASCII lower case;
// "text" means "text/plain" and "url" means "text/uri-list". It does nothing
// on a read-only or protected store.
func (d *DataTransfer) SetData(format, data string) {
	if d == nil || d.mode != dtReadWrite {
		return
	}
	f := xferFormat(format)
	for i := range d.items {
		if d.items[i].format == f {
			d.items[i].data = data
			return
		}
	}
	d.items = append(d.items, xferItem{f, data})
}

// Data returns the data stored under a format, "" when there is none or the
// store is protected. For "text/uri-list" the first line that is not a
// comment is not extracted: the stored string is returned whole.
func (d *DataTransfer) Data(format string) string {
	if d == nil || d.mode == dtProtected {
		return ""
	}
	f := xferFormat(format)
	for _, it := range d.items {
		if it.format == f {
			return it.data
		}
	}
	return ""
}

// ClearData removes the data of the given format, or all string data when no
// format is given. Files stay (the standard's clearData leaves them in a
// drag). It does nothing on a read-only or protected store.
func (d *DataTransfer) ClearData(format ...string) {
	if d == nil || d.mode != dtReadWrite {
		return
	}
	if len(format) == 0 {
		d.items = d.items[:0]
		return
	}
	f := xferFormat(format[0])
	for i := range d.items {
		if d.items[i].format == f {
			d.items = append(d.items[:i], d.items[i+1:]...)
			return
		}
	}
}

// Types returns the formats in the order they were added, then "Files" when
// the store holds files. It is the same in every mode.
func (d *DataTransfer) Types() []string {
	if d == nil {
		return nil
	}
	out := make([]string, 0, len(d.items)+1)
	for _, it := range d.items {
		out = append(out, it.format)
	}
	if len(d.files) > 0 {
		out = append(out, "Files")
	}
	return out
}

// Files returns a copy of the files in the store: none on a protected one.
func (d *DataTransfer) Files() []File {
	if d == nil || d.mode == dtProtected || len(d.files) == 0 {
		return nil
	}
	return append([]File(nil), d.files...)
}

// AddFile appends a file to a read/write store, as the host does for files
// dragged in from outside. It does nothing and returns nil on a nil, read-only
// or protected store. Past [Limits].MaxDataTransferFiles files it adds nothing
// and returns [ErrLimit].
func (d *DataTransfer) AddFile(f File) error {
	if d == nil || d.mode != dtReadWrite {
		return nil
	}
	if len(d.files) >= d.fileLimit() {
		return &limitError{"onerender: too many files in a data transfer"}
	}
	d.files = append(d.files, f)
	return nil
}

// defaultMaxDataTransferFiles is the limit of a store no page made.
const defaultMaxDataTransferFiles = 4096

// DropEffect is the operation a drag event's listener asks for: "none",
// "copy", "link" or "move". The page sets it before each dragenter and
// dragover from the allowed effects and the modifier keys; a listener may
// change it with [DataTransfer.SetDropEffect]. A nil store has "none".
func (d *DataTransfer) DropEffect() string {
	if d == nil || d.dropEffect == "" {
		return "none"
	}
	return d.dropEffect
}

// EffectAllowed is what the source of a drag allows: "none", "copy",
// "copyLink", "copyMove", "link", "linkMove", "move", "all" or
// "uninitialized" (the value of a new store, which allows everything). A nil
// store has "uninitialized".
func (d *DataTransfer) EffectAllowed() string {
	if d == nil || d.effectAllowed == "" {
		return "uninitialized"
	}
	return d.effectAllowed
}

// SetDropEffect sets the drop effect when the value is "none", "copy", "link"
// or "move"; anything else is ignored (HTML Standard section 6.11.3).
func (d *DataTransfer) SetDropEffect(v string) {
	if d == nil {
		return
	}
	switch v {
	case "none", "copy", "link", "move":
		d.dropEffect = v
	}
}

// SetEffectAllowed sets what the drag allows, as a drag source does in
// dragstart. The value must be one of the names [DataTransfer.EffectAllowed]
// lists; anything else is ignored, and so is every call on a store that is
// not read/write (HTML Standard section 6.11.3: the effect is settable only
// in the dragstart event's read/write mode).
func (d *DataTransfer) SetEffectAllowed(v string) {
	if d == nil || d.mode != dtReadWrite {
		return
	}
	switch v {
	case "none", "copy", "copyLink", "copyMove", "link", "linkMove", "move", "all", "uninitialized":
		d.effectAllowed = v
	}
}

// view returns a copy of the store in another mode for one event, sharing
// nothing a listener can change in the original.
func (d *DataTransfer) view(m dtMode) *DataTransfer {
	return &DataTransfer{dropEffect: d.dropEffect, effectAllowed: d.effectAllowed, items: d.items, files: d.files, mode: m, maxFiles: d.maxFiles, preferMove: d.preferMove}
}

// allows reports whether EffectAllowed permits an operation.
func (d *DataTransfer) allows(op string) bool {
	switch d.effectAllowed {
	case "uninitialized", "all", "":
		return op != "none"
	case "none":
		return false
	case "copy":
		return op == "copy"
	case "link":
		return op == "link"
	case "move":
		return op == "move"
	case "copyLink":
		return op == "copy" || op == "link"
	case "copyMove":
		return op == "copy" || op == "move"
	case "linkMove":
		return op == "link" || op == "move"
	}
	return false
}

// DataClipboard is a [Clipboard] that holds more than text. A clipboard that
// implements it fills the data of a paste event with every format and file it
// has and receives what a copy or cut listener set. A text-only clipboard
// gets the "text/plain" item through WriteText.
type DataClipboard interface {
	Clipboard
	// ReadData returns the clipboard's contents; nil means text only.
	ReadData() *DataTransfer
	// WriteData replaces the clipboard's contents.
	WriteData(*DataTransfer)
}

// clipboardOut runs a copy or cut event at target. text is what the default
// action copies, "" when it copies nothing; allow is false for a source whose
// contents never leave (a password field). It returns whether anything was
// written and whether the default action (cut deleting the selection) goes on.
func (p *Page) clipboardOut(target NodeID, typ, text string, allow bool) (written, def bool) {
	dt := p.NewDataTransfer()
	ok := p.dispatchTrusted(target, typ, true, true, func(e *Event) { e.DataTransfer = dt })
	clip := p.in().clip
	if !ok {
		// The listener took over: what it set is what gets written; the
		// selection is not copied and a cut deletes nothing (Clipboard
		// APIs, "fire a clipboard event ... if the event was canceled").
		if !allow || (len(dt.items) == 0 && len(dt.files) == 0) {
			return false, false
		}
		if dc, isData := clip.(DataClipboard); isData {
			dc.WriteData(dt)
		} else if s := dt.Data("text/plain"); len(dt.items) > 0 {
			clip.WriteText(s)
		}
		return true, false
	}
	if !allow || text == "" {
		return false, false
	}
	if dc, isData := clip.(DataClipboard); isData {
		d := p.NewDataTransfer()
		d.SetData("text/plain", text)
		dc.WriteData(d)
	} else {
		clip.WriteText(text)
	}
	return true, true
}

// clipboardIn runs a paste event at target with the clipboard's contents in
// a read-only store. It returns the text to insert and whether the default
// action goes on.
func (p *Page) clipboardIn(target NodeID) (text string, def bool) {
	clip := p.in().clip
	dt := p.NewDataTransfer()
	if dc, ok := clip.(DataClipboard); ok {
		if src := dc.ReadData(); src != nil {
			dt = src.view(dtReadWrite)
		}
	}
	text = clip.ReadText()
	if len(dt.items) == 0 && text != "" {
		dt.SetData("text/plain", text)
	}
	dt.mode = dtReadOnly
	ok := p.dispatchTrusted(target, "paste", true, true, func(e *Event) { e.DataTransfer = dt })
	if !ok {
		return "", false
	}
	if t := dt.Data("text/plain"); t != "" {
		text = t
	}
	return text, true
}
