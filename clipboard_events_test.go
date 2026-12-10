package onerender

import (
	"testing"
)

// dataClip is a clipboard that holds a whole data store.
type dataClip struct {
	memClipboard
	data *DataTransfer
}

func (d *dataClip) ReadData() *DataTransfer   { return d.data }
func (d *dataClip) WriteData(x *DataTransfer) { d.data = x }

func TestPasteEventCarriesClipboardFormats(t *testing.T) {
	p := newTestPage(t, `<body style="margin:8px;font:16px Liberation Sans"><input id=i value="ab">`, 400, 100)
	id := byID(t, p, "i")
	p.Focus(id, FocusOptions{})
	src := NewDataTransfer()
	src.SetData("text/plain", "plain")
	src.SetData("text/html", "<b>x</b>")
	src.SetData("application/x-custom", "42")
	src.AddFile(File{Name: "a.txt", Size: 3})
	clip := &dataClip{data: src}
	clip.s = "plain"
	p.SetClipboard(clip)
	var got *DataTransfer
	var iface string
	p.AddEventListener(id, EventPaste, func(e *Event) {
		got, iface = e.ClipboardData, e.Interface()
		got.SetData("text/plain", "changed") // read-only: ignored
	}, ListenerOptions{})
	p.SelectAll()
	if !p.Paste() {
		t.Fatal("paste refused")
	}
	if iface != "ClipboardEvent" {
		t.Fatalf("interface %q", iface)
	}
	if want := []string{"text/plain", "text/html", "application/x-custom", "Files"}; len(got.Types()) != 4 || got.Types()[3] != want[3] {
		t.Fatalf("types %v", got.Types())
	}
	if got.Data("text/html") != "<b>x</b>" || got.Data("Text") != "plain" || len(got.Files()) != 1 {
		t.Fatal("paste data not readable")
	}
	if st, _ := p.State(id); st.Value != "plain" {
		t.Fatalf("value %q", st.Value)
	}
}

func TestPasteCanceledInsertsNothing(t *testing.T) {
	p, id, clip := editPage(t)
	clip.s = "zzz"
	p.AddEventListener(id, EventPaste, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	p.SelectAll()
	if p.Paste() {
		t.Fatal("canceled paste inserted")
	}
	if st, _ := p.State(id); st.Value != "hello world" {
		t.Fatalf("value %q", st.Value)
	}
}

func TestCopyListenerReplacesData(t *testing.T) {
	p, id, clip := editPage(t)
	p.AddEventListener(id, EventCopy, func(e *Event) {
		if len(e.ClipboardData.Types()) != 0 {
			t.Errorf("copy data not empty: %v", e.ClipboardData.Types())
		}
		e.ClipboardData.SetData("text/plain", "custom")
		e.ClipboardData.SetData("text/html", "<i>c</i>")
		e.PreventDefault()
	}, ListenerOptions{})
	p.SelectAll()
	if !p.Copy() || clip.s != "custom" {
		t.Fatalf("clipboard %q", clip.s)
	}
	dc := &dataClip{}
	p.SetClipboard(dc)
	p.Copy()
	if dc.data == nil || dc.data.Data("text/html") != "<i>c</i>" {
		t.Fatal("data clipboard did not get the listener's formats")
	}
}

func TestCutCanceledDeletesNothing(t *testing.T) {
	p, id, clip := editPage(t)
	p.AddEventListener(id, EventCut, func(e *Event) {
		e.ClipboardData.SetData("text/plain", "mine")
		e.PreventDefault()
	}, ListenerOptions{})
	p.SelectAll()
	if !p.Cut() || clip.s != "mine" {
		t.Fatalf("clipboard %q", clip.s)
	}
	if st, _ := p.State(id); st.Value != "hello world" {
		t.Fatalf("cut deleted: %q", st.Value)
	}
}

func TestCopyWithoutSettingDataKeepsSelection(t *testing.T) {
	p, id, clip := editPage(t)
	p.AddEventListener(id, EventCopy, func(e *Event) { e.ClipboardData.SetData("text/plain", "ignored") }, ListenerOptions{})
	p.SelectAll()
	if !p.Copy() || clip.s != "hello world" {
		t.Fatalf("clipboard %q", clip.s)
	}
}
