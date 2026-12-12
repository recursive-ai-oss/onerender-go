package onerender

import "testing"

const partialPages = `<body style="margin:8px"><style>.t{transform:rotate(3deg)}.c{columns:2;column-gap:10px;height:90px}</style>
<div class=t><input id=a value="hello"><span>one <b id=b1>two three four five six seven eight nine ten</b> <input id=i2 value=x></span></div>
<div class=c><p>column text <i id=i1>italic that wraps over some lines of the column box</i></p><textarea id=ta>area</textarea><input id=i3></div>
<table><tr><td><input id=i4 value=cell><td><span id=s1>cell <em id=e1>text</em></span></table>
<div style="display:flex"><input id=i5><div style="position:absolute;right:0;top:0"><input id=i6 value=abs></div></div>
<span id=wrap>before <div id=blk>block in inline</div> after <input id=i7></span>
<div style="direction:rtl;width:100px"><b id=b2>rtl text that wraps around the narrow box</b> <input id=i8></div>`

// The fragments found for one node alone are the ones the index of the whole
// page lists for it, rectangle for rectangle.
func TestFragmentsOfOneNodeEqualTheIndex(t *testing.T) {
	for _, tc := range []struct{ name, src string }{{"mixed", partialPages}} {
		p := newTestPage(t, tc.src, 300, 400)
		p.Layout()
		compared, ctls := 0, 0
		for id := NodeID(1); int(id) < p.tree.Len(); id++ {
			if p.tree.nodes[id].removed {
				continue
			}
			// Fresh partial answer first, then the full index.
			p.dropIndex()
			isCtl := p.control(id) != nil || p.tree.nodes[id].synth
			var got []fragRect
			if isCtl {
				got = p.fragsOf(id)
			} else {
				got = p.fragsOwn(id)
			}
			if p.indexed {
				t.Fatalf("%s: node %d: a single lookup built the whole index", tc.name, id)
			}
			var want []fragRect
			for _, fr := range p.fragIndex()[id] {
				if fr.f.Node == id {
					want = append(want, fr)
				}
			}
			var own []fragRect
			for _, fr := range got {
				if fr.f.Node == id {
					own = append(own, fr)
				}
			}
			if len(own) != len(want) {
				t.Fatalf("%s: node %d <%s>: %d fragments, the index has %d", tc.name, id, p.tree.Tag(id), len(own), len(want))
			}
			compared += len(want)
			if isCtl {
				ctls++
			}
			for i := range want {
				if own[i] != want[i] {
					t.Fatalf("%s: node %d <%s> fragment %d: %+v, the index has %+v", tc.name, id, p.tree.Tag(id), i, own[i], want[i])
				}
			}
		}
		if compared < 40 || ctls < 8 {
			t.Errorf("%s: only %d fragments of %d controls compared", tc.name, compared, ctls)
		}
	}
}

// A key typed into a single-line field, with the frame painted after it, does
// not build the fragment index of the whole page.
func TestTypingInFieldBuildsNoIndex(t *testing.T) {
	p := newTestPage(t, fieldAnimPage(2000, false), 800, 600)
	p.Focus(byID(t, p, "f"), FocusOptions{FromKeyboard: true})
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"x", "y", "Backspace"} {
		p.KeyDown(KeyInput{Key: k})
		p.Layout()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if p.indexed {
			t.Fatalf("key %q built the fragment index", k)
		}
	}
}

// Only a box in one piece skips the cutting of a background strip: each piece
// of a span that wraps, the last included, says it is not alone.
func TestSoleInlinePiece(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:100px;font:100px/1 Liberation Sans"><span id=w>A A</span></div><div style="width:400px"><span id=one>short</span></div>`, 400, 400)
	p.Layout()
	count := func(id string) (sole, pieces int) {
		for _, fr := range p.fragIndex()[byID(t, p, id)] {
			if fr.f.Kind == FragInline {
				pieces++
				if soleInlinePiece(fr.f) {
					sole++
				}
			}
		}
		return
	}
	if sole, pieces := count("w"); pieces != 2 || sole != 0 {
		t.Errorf("wrapped span: %d of %d pieces say they are alone, want none of 2", sole, pieces)
	}
	if sole, pieces := count("one"); pieces != 1 || sole != 1 {
		t.Errorf("span in one piece: %d of %d say they are alone, want 1 of 1", sole, pieces)
	}
}
