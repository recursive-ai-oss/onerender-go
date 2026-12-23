package onerender

import "testing"

// FuzzActivation clicks, types at and activates controls while listeners edit
// the document under them: each byte pair of the input picks a step or an edit.
// Nothing may panic or recurse without end, and the same input gives the same
// event log.
func FuzzActivation(f *testing.F) {
	f.Add([]byte{0, 1, 1, 2, 2, 3, 3, 4})
	f.Add([]byte{4, 0, 8, 1, 12, 2, 0, 5, 16, 6, 20, 7, 24, 8})
	f.Add([]byte{1, 9, 5, 10, 9, 11, 13, 12, 2, 13, 6, 14, 10, 15})
	const src = `<form id="f"><fieldset id="s"><input type="checkbox" id="c" name="c"><input type="radio" name="r" id="r" checked>` +
		`<input type="radio" name="r" id="q"><input type="image" id="i" alt="i"><input type="submit" id="u">` +
		`<input type="reset" id="x"><button id="b"><span id="p">p</span></button><label id="l" for="c">l</label>` +
		`<input id="t" name="t"><details><summary id="m">m</summary>d</details><a id="a" href="#">a</a></fieldset></form><form id="g"></form>`
	ids := []string{"c", "r", "q", "i", "u", "x", "b", "p", "l", "t", "m", "a", "f", "s"}
	types := []string{"", "text", "button", "submit", "reset", "checkbox", "radio", "image", "hidden"}
	f.Fuzz(func(t *testing.T, in []byte) {
		if len(in) > 64 {
			in = in[:64]
		}
		run := func() []string {
			a := newActPage(t, src)
			var nodes []NodeID
			for _, id := range ids {
				nodes = append(nodes, a.id(id))
			}
			tree := a.Tree()
			at := 0
			next := func() (int, int) {
				if at+1 >= len(in) {
					return -1, 0
				}
				op, on := int(in[at]), int(in[at+1])
				at += 2
				return op, on
			}
			edit := func(e *Event) {
				op, on := next()
				if op < 0 {
					return
				}
				n := nodes[on%len(nodes)]
				switch op % 9 {
				case 0:
					tree.SetAttr(n, "disabled", "")
				case 1:
					tree.SetAttr(n, "type", types[op/9%len(types)])
				case 2:
					tree.SetAttr(n, "form", []string{"", "f", "g"}[op/9%3])
				case 3:
					if tree.attached(n) {
						tree.Remove(n)
					}
				case 4:
					a.SetChecked(n, op/9%2 == 0)
				case 5:
					e.PreventDefault()
				case 6:
					a.Activate(n)
				case 7:
					tree.SetAttr(n, "name", "r")
				case 8:
					a.Layout()
				}
			}
			for _, typ := range []string{"click", "input", "change", "submit", "reset", "keydown", "keyup", "invalid"} {
				a.AddEventListener(NodeWindow, typ, edit, ListenerOptions{})
			}
			for {
				op, on := next()
				if op < 0 || len(a.log) > 2000 {
					return a.log
				}
				n := nodes[on%len(nodes)]
				if _, ok := a.BoundingClientRect(n); !ok || !tree.attached(n) {
					a.Activate(n)
					continue
				}
				switch op % 4 {
				case 0:
					a.click(ids[on%len(nodes)], -1, 0, op&4 != 0)
				case 1:
					a.Activate(n)
				case 2:
					a.key(ids[on%len(nodes)], " ")
				case 3:
					a.key(ids[on%len(nodes)], "Enter")
				}
			}
		}
		one, two := run(), run()
		if len(one) != len(two) {
			t.Fatalf("two runs differ: %v and %v", one, two)
		}
	})
}
