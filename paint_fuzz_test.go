package onerender

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

// buildFuzzList decodes a byte stream into display list calls: each group of
// bytes picks an operation and its arguments, so any input is a (possibly
// invalid) sequence of calls. It never opens more than the list allows.
func buildFuzzList(data []byte) *DisplayList {
	l := NewDisplayList()
	var open []ItemKind // the push kinds still open, innermost last
	next := func() byte {
		if len(data) == 0 {
			return 0
		}
		b := data[0]
		data = data[1:]
		return b
	}
	f := func() float64 {
		// small coordinates mostly, with the occasional wild value
		switch b := next(); b {
		case 255:
			return math.NaN()
		case 254:
			return 1e12
		case 253:
			return math.Inf(-1)
		default:
			return float64(int8(b)) * 3
		}
	}
	id := uint32(0)
	nextID := func() ItemID {
		id++
		if b := next(); b == 0 {
			return 0 // an invalid id now and then
		} else if b == 1 && id > 1 {
			return MakeItemID(id-1, 1, 0) // a duplicate
		}
		return MakeItemID(id, 1, 0)
	}
	for len(data) > 0 {
		var err error
		switch op := next() % 16; op {
		case 0:
			err = l.FillRect(nextID(), Rect{f(), f(), f(), f()}, solid(float32(next())/255, 0, 0))
		case 1:
			err = l.FillRoundedRect(nextID(), Rect{f(), f(), f(), f()}, Radii{f(), f(), f(), f(), f(), f(), f(), f()}, solid(0, 1, 0))
		case 2:
			err = l.PushClipRect(nextID(), Rect{f(), f(), f(), f()})
			if err == nil {
				open = append(open, ItemPushClipRect)
			}
		case 3:
			err = l.PushTransform(nextID(), Matrix{f() / 30, f() / 30, f() / 30, f() / 30, f(), f()})
			if err == nil {
				open = append(open, ItemPushTransform)
			}
		case 4:
			err = l.PushGroup(nextID(), float64(next())/128, BlendMode(next()%20))
			if err == nil {
				open = append(open, ItemPushGroup)
			}
		case 5:
			err = l.PushTransform3D(nextID(), Matrix3D{1, f() / 30, 0, f() / 900, 0, 1, 0, 0, 0, 0, 1, f() / 900, f(), f(), 0, 1})
			if err == nil {
				open = append(open, ItemPushTransform3D)
			}
		case 6, 7:
			// pop whatever is innermost, or a wrong kind on purpose
			var k ItemKind
			if len(open) > 0 && op == 6 {
				k = open[len(open)-1]
			} else {
				k = ItemPushClipRect
			}
			switch k {
			case ItemPushClipRect:
				err = l.PopClip()
			case ItemPushGroup:
				err = l.PopGroup()
			default:
				err = l.PopTransform()
			}
			if err == nil && len(open) > 0 {
				open = open[:len(open)-1]
			}
		case 8:
			var pb PathBuilder
			pb.MoveTo(f(), f())
			for i := int(next() % 6); i > 0; i-- {
				pb.LineTo(f(), f())
			}
			err = l.FillPath(nextID(), pb.P, FillRule(next()%2), solid(0, 0, 1))
		case 9:
			err = l.DrawShadow(nextID(), Rect{f(), f(), f(), f()}, Radii{}, ShadowData{Color: Color{0, 0, 0, 1}, Blur: f(), Spread: f(), Offset: [2]float64{f(), f()}})
		case 10:
			err = l.PushHost(nextID(), int32(next()))
			if err == nil {
				open = append(open, ItemPushHost)
			}
		case 11:
			err = l.PushFilter(nextID(), []FilterOp{{Kind: FilterBlur, A: f()}})
			if err == nil {
				open = append(open, ItemPushFilter)
			}
		default:
			err = l.FillRect(nextID(), Rect{f(), f(), 10, 10}, solid(1, 1, 1))
		}
		_ = err
		// pops of kinds that need a different method are left open: the list
		// must stay consistent either way
		for len(open) > 0 && l.OpenDepth() < len(open) {
			open = open[:len(open)-1]
		}
	}
	return l
}

func FuzzDisplayList(f *testing.F) {
	f.Add([]byte{0, 5, 1, 2, 3, 4, 6, 0})
	f.Add([]byte{2, 5, 9, 9, 9, 9, 3, 5, 1, 1, 1, 1, 1, 1, 0, 5, 7, 7, 7, 7, 6, 6})
	f.Add([]byte{5, 5, 100, 100, 100, 100, 100, 100, 0, 5, 1, 1, 1, 1})
	f.Fuzz(func(t *testing.T, data []byte) {
		l := buildFuzzList(data)
		// whatever was refused, the list holds only valid items
		for i := 0; i < l.Len(); i++ {
			it := l.Item(i)
			for _, v := range []float64{it.Local.X, it.Local.Y, it.Local.W, it.Local.H} {
				if math.IsNaN(v) || math.Abs(v) > 4*ListMaxCoordinate {
					t.Fatalf("item %d has bounds %v", i, it.Local)
				}
			}
			if it.ID == 0 && !it.Kind.IsPop() {
				t.Fatalf("item %d has no id", i)
			}
		}
		// close what is open: the list must then validate
		for l.OpenDepth() > 0 {
			var err error
			// try each pop; one of them closes the innermost scope
			if err = l.PopClip(); err != nil {
				if err = l.PopGroup(); err != nil {
					if err = l.PopTransform(); err != nil {
						if err = l.PopHost(); err != nil {
							if err = l.PopFilter(); err != nil {
								t.Fatalf("cannot close the innermost scope: %v", err)
							}
						}
					}
				}
			}
		}
		// refused adds are the list's sticky error; nothing else is wrong
		if err := l.Validate(); err != l.Err() {
			t.Fatalf("Validate = %v, want the sticky error %v", err, l.Err())
		}
		// the same input gives the same list
		again := buildFuzzList(data)
		for again.OpenDepth() > 0 {
			if again.PopClip() != nil && again.PopGroup() != nil && again.PopTransform() != nil && again.PopHost() != nil && again.PopFilter() != nil {
				break
			}
		}
		if again.Len() != l.Len() {
			t.Fatalf("lengths %d and %d for the same input", again.Len(), l.Len())
		}
		for i := 0; i < l.Len(); i++ {
			if l.Item(i).Content != again.Item(i).Content || l.Item(i).Context != again.Item(i).Context {
				t.Fatalf("item %d hashes differ between two builds", i)
			}
		}
		// retained lists reject what is not valid and patch what is
		r := NewRetainedList()
		b := r.Begin()
		for i := 0; i < l.Len(); i++ {
			if l.Item(i).Kind == ItemFillRect {
				b.FillRect(l.Item(i).ID, l.Item(i).Rect, l.Item(i).Paint)
			}
		}
		if err := r.Commit(); err != nil {
			t.Fatal(err)
		}
		err := r.PatchTransform(MakeItemID(binary.LittleEndian.Uint32(append(data, 0, 0, 0, 0)), 1, 0), Matrix{1, 0, 0, 1, 1, 1})
		if err != nil && !errors.Is(err, ErrListPatchTarget) {
			t.Fatalf("patching a missing item: %v", err)
		}
	})
}

// FuzzPaint paints hostile pages: no panic, a valid list, the same list
// twice, bounded items.
func FuzzPaint(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s, "")
	}
	for _, d := range paintDecls {
		f.Add(`<div style="`+d+`">text <b>b</b></div>`, "")
	}
	f.Add(`<svg width=10 height=10><clipPath id=c><path d="M0 0 L5 5 A1e9 1e9 0 1 1 3 3"/></clipPath></svg><div style="clip-path:url(#c);width:20px;height:20px;background:red"></div>`, "")
	f.Add(`<div style="perspective:1px"><div style="transform:rotateY(89.9deg) translateZ(1e9px);width:1e9px;height:5px"></div></div>`, "")
	f.Add(`<ul style="column-count:50;column-rule:1px dashed"><li>`+"x</li><li>y</li></ul>", `li{list-style:circle inside}`)
	f.Fuzz(func(t *testing.T, html, css string) {
		p := fuzzPage(t, "<style>"+css+"</style>"+html, 300, 200)
		if p == nil {
			return
		}
		l1, l2 := NewDisplayList(), NewDisplayList()
		e1 := p.Paint(l1, PaintOptions{Tags: true})
		e2 := p.Paint(l2, PaintOptions{Tags: true})
		if (e1 == nil) != (e2 == nil) {
			t.Fatalf("paint errors differ: %v and %v", e1, e2)
		}
		if err := l1.Validate(); err != nil {
			t.Fatal(err)
		}
		if l1.Len() > ListMaxItems {
			t.Fatalf("%d items", l1.Len())
		}
		if !listsEqual(t, l1, l2) {
			t.Fatal("painting twice gives different lists")
		}
	})
}
