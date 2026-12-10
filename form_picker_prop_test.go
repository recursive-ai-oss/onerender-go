package onerender

import (
	"fmt"
	"math/rand"
	"testing"
)

const pickerPage = `<!doctype html><body style="margin:6px;font:14px Liberation Sans"><form>
<input id=d type=date value=2024-02-14><input id=t type=time step=1><input id=m type=month><input id=w type=week min=2024-W02>
<input id=l type=datetime-local><input id=c type=color value="#336699"><input id=f type=file multiple><input id=s list=dl>
<input id=n type=number list=dl><datalist id=dl><option value=apple><option value=banana label=Yellow><option value=cherry></datalist>
<p>text after</p></form>`

var pickerIDs = []string{"d", "t", "m", "w", "l", "c", "f", "s", "n"}

// TestPickersEqualFresh drives the date, time, colour, file and suggestion
// controls with random keys, presses and script calls, and checks that the
// page ends where a page made fresh from the same control state lays out and
// paints the same: no state is held in nodes the edits left behind.
func TestPickersEqualFresh(t *testing.T) {
	seeds := 120
	if testing.Short() {
		seeds = 30
	}
	keys := []string{"ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Tab", "Enter", " ", "Escape", "Backspace", "Delete", "PageUp", "PageDown", "Home", "End", "F4",
		"1", "2", "5", "0", "a", "p", "m", "#", "f", "x"}
	values := []string{"", "2024-01-31", "12:30", "2026-07", "2021-W52", "2020-W53", "2024-05-06T07:08:09", "#abcdef", "nonsense", "banana"}
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		p := newTestPage(t, pickerPage, 520, 400)
		paintList(t, p)
		for step := 0; step < 25; step++ {
			id := byID(t, p, pickerIDs[r.Intn(len(pickerIDs))])
			switch r.Intn(7) {
			case 0:
				p.Focus(id, FocusOptions{FromKeyboard: r.Intn(2) == 0})
			case 1:
				p.SetValue(id, values[r.Intn(len(values))])
			case 2:
				rc, _ := p.BoundingClientRect(id)
				x, y := rc.X+r.Float64()*rc.W, rc.Y+r.Float64()*rc.H
				if r.Intn(3) == 0 {
					x = rc.X + rc.W - 6
				}
				p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
				p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
				p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
			case 3:
				if c := p.control(id); c != nil && c.kind == ckFile {
					p.SetFiles(id, []File{{Name: fmt.Sprint("f", r.Intn(3), ".txt"), Size: int64(r.Intn(100))}, {Name: "two"}})
				}
			case 4:
				x, y := r.Float64()*520, r.Float64()*300
				p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
			default:
				for k := 0; k < 1+r.Intn(3); k++ {
					key(p, keys[r.Intn(len(keys))], Modifiers(r.Intn(2))*ModAlt)
				}
			}
			p.Layout()
		}
		p.Layout()
		got := paintList(t, p)
		gotGeom := dumpGeometry(p)

		// the same state in a fresh page
		f := newTestPage(t, pickerPage, 520, 400)
		for _, name := range pickerIDs {
			a, b := byID(t, p, name), byID(t, f, name)
			ca, cb := p.control(a), f.control(b)
			cb.value, cb.dirty = ca.value, ca.dirty
			cb.files = append([]File(nil), ca.files...)
			if ca.dt != nil {
				cb.dt.v, cb.dt.cur, cb.dt.buf = ca.dt.v, ca.dt.cur, ca.dt.buf
			}
			if ca.pop != nil {
				pp := *ca.pop
				cb.pop = &pp
			}
			cb.selA, cb.selF = ca.selA, ca.selF
			f.tree.mark(b, dirtyAttrs)
		}
		fi, pi := f.in(), p.in()
		fi.open, fi.hover, fi.active = pi.open, pi.hover, pi.active
		if pi.focus != NoNode {
			f.Focus(pi.focus, FocusOptions{FromKeyboard: pi.focusKeyboard, FromPointer: !pi.focusKeyboard})
			for _, name := range pickerIDs {
				if cb, ca := f.control(byID(t, f, name)), p.control(byID(t, p, name)); ca.dt != nil {
					cb.dt.cur, cb.dt.buf = ca.dt.cur, ca.dt.buf
				}
			}
		}
		fi.caretT = pi.caretT
		f.Layout()
		want := paintList(t, f)
		if g := dumpGeometry(f); g != gotGeom {
			t.Fatalf("seed %d: geometry differs from a fresh page\n%s", seed, firstDiff(gotGeom, g))
		}
		// Nodes the page makes for a control are numbered in the order they
		// were made, so the items are compared by what they draw, not by owner.
		if msg := sameDrawing(got, want); msg != "" {
			t.Fatalf("seed %d: paint differs from a fresh page: %s", seed, msg)
		}
	}
}

func sameDrawing(a, b *DisplayList) string {
	if a.Len() != b.Len() {
		return fmt.Sprintf("%d items against %d", a.Len(), b.Len())
	}
	for i := 0; i < a.Len(); i++ {
		x, y := a.Item(i), b.Item(i)
		if x.Kind != y.Kind || x.Rect != y.Rect || x.Content != y.Content || x.Paint != y.Paint || x.Radii != y.Radii || x.Opacity != y.Opacity {
			return fmt.Sprintf("item %d: %v %v against %v %v", i, x.Kind, x.Rect, y.Kind, y.Rect)
		}
	}
	return ""
}
