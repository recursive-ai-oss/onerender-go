package onerender

import (
	"testing"
)

// FuzzExternalDrag drives a host drag with an arbitrary command string over
// a page of controls, listeners that accept some drags and the clipboard
// events. The drag must end cleanly and nothing may panic.
func FuzzExternalDrag(f *testing.F) {
	f.Add("\x00\x01\x01\x02\x03", "text", true)
	f.Add("\x00\x01\x04\x01\x02\x05\x06\x03", "", false)
	f.Add("\x00\x04\x04\x01\x07\x02", "héllo \U0001F600", true)
	f.Fuzz(func(t *testing.T, cmds, text string, files bool) {
		p := newTestPage(t, dragHTML, 400, 300)
		for _, id := range []string{"zone", "txt", "ed"} {
			n := byID(t, p, id)
			for _, typ := range []string{EventDragEnter, EventDragOver} {
				p.AddEventListener(n, typ, func(e *Event) { e.PreventDefault(); e.DataTransfer.SetDropEffect("move") }, ListenerOptions{})
			}
		}
		dt := NewDataTransfer()
		if text != "" {
			dt.SetData("text/plain", text)
		}
		if files {
			dt.AddFile(File{Name: "a"})
		}
		x, y := 10.0, 10.0
		for i, r := range []rune(cmds) {
			if i > 100 {
				break
			}
			in := PointerInput{X: x, Y: y, Modifiers: Modifiers(r >> 4 & 15)}
			switch r & 15 {
			case 0:
				p.BeginExternalDrag(dt, in)
			case 1, 2:
				p.MoveExternalDrag(in)
			case 3:
				p.DropExternalDrag(in)
			case 4:
				x, y = float64(int(r)*7%420)-10, float64(int(r)*13%320)-10
			case 5:
				p.CancelDrag()
			case 6:
				p.MoveExternalDrag(PointerInput{Action: PointerLeave})
			case 7:
				p.Advance(400)
			}
			if op := p.DragOperation(); op != "none" && op != "copy" && op != "move" && op != "link" {
				t.Fatalf("operation %q", op)
			}
		}
		p.CancelDrag()
		if p.IsExternalDrag() {
			t.Fatal("drag survived CancelDrag")
		}
	})
}

// FuzzMatchMedia gives MatchMedia arbitrary query text: it must neither
// panic nor leak a watch, and an answer must be stable.
func FuzzMatchMedia(f *testing.F) {
	f.Add("(prefers-color-scheme: dark)")
	f.Add("screen and (min-width: 100px), print")
	f.Add("(((")
	f.Fuzz(func(t *testing.T, q string) {
		p := newTestPage(t, `<body>x`, 100, 100)
		w := matchMedia(t, p, q)
		m := w.Matches()
		p.SetMedia(MediaFeatures{DarkScheme: true, ForcedColors: true})
		p.SetMedia(MediaFeatures{})
		if w.Matches() != m {
			t.Fatal("the answer changed after returning to the same environment")
		}
		w.Close()
		if len(p.watches) != 0 {
			t.Fatal("watch leaked")
		}
	})
}

// FuzzDataTransfer checks the data store's formats and modes.
func FuzzDataTransfer(f *testing.F) {
	f.Add("Text", "a")
	f.Add("", "")
	f.Fuzz(func(t *testing.T, format, data string) {
		d := NewDataTransfer()
		d.SetData(format, data)
		if got := d.Data(format); got != data {
			t.Fatalf("%q: stored %q, read %q", format, data, got)
		}
		ro := d.view(dtReadOnly)
		ro.SetData(format, "x")
		ro.ClearData()
		if ro.Data(format) != data {
			t.Fatal("a read-only store changed")
		}
		if d.view(dtProtected).Data(format) != "" {
			t.Fatal("a protected store gave data")
		}
		d.ClearData(format)
		if d.Data(format) != "" {
			t.Fatal("ClearData left the format")
		}
	})
}

// FuzzSystemColors sets an arbitrary palette in forced colors mode over a page
// of controls and asks for the paint and the app regions; nothing may panic
// and the list is the same for the same palette.
func FuzzSystemColors(f *testing.F) {
	f.Add("Canvas", "#102030", true, true)
	f.Add("highlight", "rgb(1 2 3 / 50%)", false, true)
	f.Add("ButtonBorder", "not a colour", true, false)
	f.Add("", "", false, false)
	f.Fuzz(func(t *testing.T, key, val string, dark, forced bool) {
		m := MediaFeatures{ForcedColors: forced, DarkScheme: dark, SystemColors: map[string]string{key: val}}
		p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t), Media: &m})
		if err := p.LoadDocument(parseHTML(t, forcedHTML)); err != nil {
			t.Skip()
		}
		p.Layout()
		a := dumpList(p)
		_ = p.AppRegionAt(10, 10)
		p.SetMedia(MediaFeatures{})
		p.SetMedia(m)
		if b := dumpList(p); a != b {
			t.Fatal("same palette, different list")
		}
	})
}
