package onerender

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// actPage is a page that writes down what a click does: the events named, the
// submissions and, for a checkbox, the state each listener sees.
type actPage struct {
	*Page
	t    *testing.T
	log  []string
	subs []string
}

func newActPage(t *testing.T, body string) *actPage {
	t.Helper()
	a := &actPage{Page: newTestPage(t, `<!doctype html><body style="margin:0;font:16px/20px sans-serif">`+body, 600, 500), t: t}
	a.SetSubmitHandler(func(s FormSubmission) {
		var e []string
		for _, x := range s.Entries {
			e = append(e, x.Name+"="+x.Value)
		}
		a.subs = append(a.subs, strings.Join(e, "&"))
	})
	for _, typ := range []string{"click", "input", "change", "submit", "reset", "invalid", "command", "toggle"} {
		a.AddEventListener(NodeWindow, typ, func(e *Event) {
			id, _ := a.Tree().Attr(e.Target, "id")
			a.log = append(a.log, e.Type+":"+id)
		}, ListenerOptions{Capture: true})
	}
	return a
}

func (a *actPage) on(id, typ string, fn func(*Event)) {
	a.AddEventListener(byID(a.t, a.Page, id), typ, fn, ListenerOptions{})
}

func (a *actPage) id(id string) NodeID { return byID(a.t, a.Page, id) }

// click presses and releases the primary button, or taps, at an offset from
// the element's border box; a negative offset is its middle.
func (a *actPage) click(id string, dx, dy float64, touch bool) {
	a.t.Helper()
	a.Layout()
	r, ok := a.BoundingClientRect(a.id(id))
	if !ok {
		a.t.Fatalf("%s has no box", id)
	}
	if dx < 0 {
		dx, dy = r.W/2, r.H/2
	}
	in := PointerInput{Action: PointerDown, X: r.X + dx, Y: r.Y + dy}
	if touch {
		in.PointerType = PointerTouch
	}
	a.Pointer(in)
	in.Action = PointerUp
	a.Pointer(in)
}

func (a *actPage) key(id, key string) {
	a.Layout()
	a.Focus(a.id(id), FocusOptions{FromKeyboard: true})
	a.KeyDown(KeyInput{Key: key})
	a.KeyUp(KeyInput{Key: key})
}

// do reaches an element by one of the routes a user or a script has.
func (a *actPage) do(route, id string) {
	a.t.Helper()
	switch route {
	case "mouse":
		a.click(id, -1, 0, false)
	case "touch":
		a.click(id, -1, 0, true)
	case "activate":
		a.Activate(a.id(id))
	case "space":
		a.key(id, " ")
	case "enter":
		a.key(id, "Enter")
	case "dispatch":
		// a mouse click event a host kept and sends again, as a script
		// dispatching a new MouseEvent does
		var ev Event
		h := a.AddEventListener(NodeWindow, "click", func(e *Event) { ev = *e }, ListenerOptions{})
		a.Activate(a.id("probe"))
		a.RemoveEventListener(h)
		a.log, a.subs = nil, nil
		a.DispatchEvent(a.id(id), &ev)
	}
}

var clickRoutes = []string{"mouse", "touch", "activate", "space", "enter", "dispatch"}

func (a *actPage) check(what string, got, want any) {
	a.t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		a.t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

const submitForm = `<i id="probe">p</i>
<form id="f"><fieldset id="set"><input type="hidden" name="h" id="h" value="old">
<button id="btn" name="b" value="1">button</button>
<input type="submit" id="inp" name="i" value="Go">
<input type="image" id="img" name="img" alt="img" style="position:absolute;left:100px;top:300px;width:60px;height:30px;border:3px solid;padding:5px">
</fieldset></form>
<form id="g"><input type="hidden" name="other" value="2"></form>`

func TestSubmitButtons(t *testing.T) {
	entries := map[string]string{"btn": "h=old&b=1", "inp": "h=old&i=Go", "img": "h=old&img.x=0&img.y=0"}
	for _, button := range []string{"btn", "inp", "img"} {
		for _, route := range clickRoutes {
			t.Run(button+"/"+route, func(t *testing.T) {
				a := newActPage(t, submitForm)
				a.do(route, button)
				want := entries[button]
				if button == "img" && (route == "mouse" || route == "touch") {
					// the middle of a 60x30 image with 5px padding, from the padding
					// edge: the 3px border is not counted
					want = "h=old&img.x=35&img.y=20"
				}
				a.check("submissions", a.subs, []string{want})
				a.check("events", a.log, []string{"click:" + button, "submit:f"})
			})
		}
	}
}

// What a listener does to a submit button or its form counts for the click
// that is being handled.
func TestClickListenerAndSubmit(t *testing.T) {
	set := func(id, name, value string) func(*actPage, string) {
		return func(a *actPage, b string) {
			target := id
			if target == "" {
				target = b
			}
			a.Tree().SetAttr(a.id(target), name, value)
		}
	}
	changes := []struct {
		name string
		what func(a *actPage, button string)
		subs map[string]string // nil: no submission
	}{
		{"disables", set("", "disabled", ""), nil},
		{"disables fieldset", set("set", "disabled", ""), nil},
		{"changes type", func(a *actPage, b string) { a.Tree().SetAttr(a.id(b), "type", "button") }, nil},
		{"removes button", func(a *actPage, b string) { a.Tree().Remove(a.id(b)) }, nil},
		{"removes form", func(a *actPage, b string) { a.Tree().Remove(a.id("f")) }, nil},
		{"moves to another form", set("", "form", "g"), map[string]string{"btn": "b=1&other=2", "inp": "i=Go&other=2", "img": "img.x=0&img.y=0&other=2"}},
		{"names no form", set("", "form", ""), nil},
	}
	for _, c := range changes {
		for _, button := range []string{"btn", "inp", "img"} {
			for _, route := range []string{"mouse", "activate", "space"} {
				t.Run(c.name+"/"+button+"/"+route, func(t *testing.T) {
					a := newActPage(t, submitForm)
					a.on(button, "click", func(*Event) { c.what(a, button) })
					a.do(route, button)
					var want []string
					if w, ok := c.subs[button]; ok {
						if button == "img" && route == "mouse" {
							w = strings.Replace(w, "x=0&img.y=0", "x=35&img.y=20", 1)
						}
						want = []string{w}
					}
					a.check("submissions", a.subs, want)
				})
			}
		}
	}
}

func TestListenerTurnsButtonOn(t *testing.T) {
	a := newActPage(t, `<form id="f"><button type="button" id="b">b</button></form>`)
	a.on("b", "click", func(*Event) { a.Tree().SetAttr(a.id("b"), "type", "submit") })
	a.do("mouse", "b")
	a.check("events", a.log, []string{"click:b", "submit:f"})
}

// The submit event's listeners change what is sent, and can stop it by taking
// the form out of the document.
func TestSubmitListeners(t *testing.T) {
	a := newActPage(t, submitForm)
	a.on("f", "submit", func(*Event) {
		a.Tree().SetAttr(a.id("h"), "value", "new")
		a.Activate(a.id("btn")) // the form is already submitting
	})
	a.do("activate", "btn")
	a.check("submissions", a.subs, []string{"h=new&b=1"})

	a = newActPage(t, submitForm)
	a.on("f", "submit", func(*Event) { a.Tree().Remove(a.id("f")) })
	a.do("activate", "btn")
	a.check("submissions", a.subs, []string(nil))
}

// What a click activates is settled before the listeners run.
func TestActivationTargetBeforeListeners(t *testing.T) {
	a := newActPage(t, `<form id="f"><button id="b"><span id="s">go</span></button></form>`)
	a.on("s", "click", func(*Event) { a.Tree().Remove(a.id("s")) })
	a.do("mouse", "s")
	a.check("submissions", len(a.subs), 1)
}

func TestClickAgainInsideClick(t *testing.T) {
	a := newActPage(t, `<input type="checkbox" id="c">`)
	n := 0
	a.on("c", "click", func(*Event) {
		n++
		a.Activate(a.id("c"))
	})
	a.do("activate", "c")
	a.check("calls", n, 1)
	a.check("checked", a.control(a.id("c")).checked, true)
}

const checkForm = `<i id="probe">p</i>
<form id="f"><fieldset id="set"><input type="checkbox" id="c" name="c">
<input type="radio" name="r" id="r1" checked><input type="radio" name="r" id="r2">
<label id="lc" for="c">check</label> <label id="lr" for="r2">radio</label></fieldset></form>`

// checks is the checkedness of c, r1 and r2.
func (a *actPage) checks() string {
	var s []byte
	for _, id := range []string{"c", "r1", "r2"} {
		c := a.control(a.id(id))
		switch {
		case c == nil:
			s = append(s, '-')
		case c.checked:
			s = append(s, '1')
		default:
			s = append(s, '0')
		}
	}
	return string(s)
}

// A listener reads the state the click gave the box, whatever made the click.
func TestCheckednessBeforeListeners(t *testing.T) {
	for _, route := range []string{"mouse", "touch", "activate", "space", "dispatch"} {
		for _, box := range []struct{ id, during, after, label string }{
			{"c", "110", "110", "lc"}, {"r2", "001", "001", "lr"},
		} {
			for _, at := range []string{box.id, box.label} {
				if at == box.label && (route == "space" || route == "dispatch") {
					continue
				}
				t.Run(route+"/"+at, func(t *testing.T) {
					a := newActPage(t, checkForm)
					var during []string
					a.on(box.id, "click", func(*Event) { during = append(during, a.checks()) })
					a.do(route, at)
					a.check("during", during, []string{box.during})
					a.check("after", a.checks(), box.after)
					n := len(a.log)
					a.check("events", a.log[max(n-3, 0):], []string{"click:" + box.id, "input:" + box.id, "change:" + box.id})
				})
			}
		}
	}
}

func TestClickListenerAndCheckbox(t *testing.T) {
	cases := []struct {
		name, box string
		what      func(a *actPage, e *Event)
		events    string // after the click
		checks    string
	}{
		{"cancels box", "c", func(a *actPage, e *Event) { e.PreventDefault() }, "", "010"},
		{"cancels radio", "r2", func(a *actPage, e *Event) { e.PreventDefault() }, "", "010"},
		{"sets checked", "c", func(a *actPage, e *Event) { a.SetChecked(a.id("c"), false) }, "input change", "010"},
		{"removes box", "c", func(a *actPage, e *Event) { a.Tree().Remove(a.id("c")) }, "", ""},
		{"removes radio", "r2", func(a *actPage, e *Event) { a.Tree().Remove(a.id("r2")) }, "", ""},
		{"changes type", "c", func(a *actPage, e *Event) { a.Tree().SetAttr(a.id("c"), "type", "text") }, "", ""},
		{"changes type and cancels", "c", func(a *actPage, e *Event) {
			a.Tree().SetAttr(a.id("c"), "type", "text")
			e.PreventDefault()
		}, "", ""},
		{"disables", "c", func(a *actPage, e *Event) { a.Tree().SetAttr(a.id("c"), "disabled", "") }, "input change", "110"},
		// the radio that had the check left the group: the clicked one keeps it
		{"regroups and cancels", "r2", func(a *actPage, e *Event) {
			a.Tree().SetAttr(a.id("r1"), "name", "x")
			e.PreventDefault()
		}, "", "001"},
	}
	for _, c := range cases {
		for _, route := range []string{"mouse", "activate"} {
			t.Run(c.name+"/"+route, func(t *testing.T) {
				a := newActPage(t, checkForm)
				a.on(c.box, "click", func(e *Event) { c.what(a, e) })
				a.do(route, c.box)
				var got []string
				for _, e := range a.log {
					if typ, _, _ := strings.Cut(e, ":"); typ == "input" || typ == "change" {
						got = append(got, typ)
					}
				}
				a.check("events", strings.Join(got, " "), c.events)
				if c.checks != "" {
					a.check("checks", a.checks(), c.checks)
				}
			})
		}
	}
}

func TestImplicitSubmission(t *testing.T) {
	cases := []struct {
		name, body, from string
		subs             []string
	}{
		{"text", `<form><input id="x" name="q" value="v"></form>`, "x", []string{"q=v"}},
		{"two fields", `<form><input id="x" name="q"><input name="r"></form>`, "x", nil},
		{"checkbox", `<form><input type="checkbox" id="x" name="c"><button name="b">b</button></form>`, "x", []string{"b="}},
		{"radio", `<form><input type="radio" id="x" name="c" checked><input type="submit" name="s" value="S"></form>`, "x", []string{"c=on&s=S"}},
		{"image is the default button", `<form><input id="x" name="q"><input type="image" name="i" alt="i"><button name="b">b</button></form>`, "x", []string{"q=&i.x=0&i.y=0"}},
		{"upper case type is no submit button", `<form><button type="BUTTON" name="a">a</button><button name="b">b</button><input id="x" name="q"></form>`, "x", []string{"b=&q="}},
		{"disabled default", `<form><button disabled>a</button><button name="b">b</button><input id="x" name="q"></form>`, "x", nil},
		{"command button is no submit button", `<form><button command="--x" commandfor="x">a</button><button name="b">b</button><input id="x" name="q"></form>`, "x", []string{"b=&q="}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := newActPage(t, c.body)
			a.key("x", "Enter")
			a.check("submissions", a.subs, c.subs)
		})
	}
	// the default button is the first in tree order, not the first made
	t.Run("tree order", func(t *testing.T) {
		a := newActPage(t, `<form id="f"><input id="x" name="q"><button name="b">b</button></form>`)
		tr := a.Tree()
		b := tr.NewElement("button", nil)
		tr.SetAttr(b, "name", "first")
		tr.InsertBefore(a.id("f"), b, a.id("x"))
		a.key("x", "Enter")
		a.check("submissions", a.subs, []string{"first=&q="})
	})
}

func TestImageButtonCommandsAndPopovers(t *testing.T) {
	a := newActPage(t, `<input type="image" alt="i" id="i" popovertarget="p"><div popover id="p">p</div>`)
	a.do("mouse", "i")
	a.check("shown", a.topIndex(a.id("p")) >= 0, true)
	for _, typ := range []string{"button", "input"} {
		src := `<button id="b" popovertarget="p">b</button>`
		if typ == "input" {
			src = `<input type="button" id="b" value="b" popovertarget="p">`
		}
		a = newActPage(t, src+`<div popover id="p">p</div>`)
		a.on("b", "click", func(*Event) { a.Tree().SetAttr(a.id("b"), "disabled", "") })
		a.do("mouse", "b")
		a.check(typ+" disabled by its listener", slices.Contains(a.log, "toggle:p") || a.topIndex(a.id("p")) >= 0, false)
	}
}

func TestEnterFollowsLink(t *testing.T) {
	a := newActPage(t, `<a id="a" href="#x">x</a>`)
	a.key("a", "Enter")
	a.check("events", a.log, []string{"click:a"})
}

func TestSpaceCanceledOnKeyDown(t *testing.T) {
	a := newActPage(t, `<button id="b">b</button>`)
	a.on("b", "keydown", func(e *Event) { e.PreventDefault() })
	a.key("b", " ")
	a.check("events", a.log, []string(nil))
}

func TestKeyClickIsTrusted(t *testing.T) {
	a := newActPage(t, `<button id="b">b</button><label id="l" for="c">l</label><input type="checkbox" id="c">`)
	var trusted []bool
	for _, id := range []string{"b", "c"} {
		a.on(id, "click", func(e *Event) { trusted = append(trusted, e.Trusted) })
	}
	a.key("b", "Enter")
	a.key("b", " ")
	a.do("mouse", "l")
	a.do("activate", "b")
	a.check("trusted", trusted, []bool{true, true, true, false})
}

// The coordinate an image button submits counts from its padding edge and is
// rounded from where the pointer was, fraction and all.
func TestImageButtonCoordinate(t *testing.T) {
	for _, c := range []struct {
		dx, dy float64
		want   string
	}{
		{20, 15, "h=old&img.x=17&img.y=12"},
		{1, 2, "h=old&img.x=-2&img.y=-1"},
		{30.6, 20.4, "h=old&img.x=28&img.y=17"},
	} {
		a := newActPage(t, submitForm)
		a.click("img", c.dx, c.dy, false)
		a.check("submissions", a.subs, []string{c.want})
	}
}

// A focused element taken out with Tree.Remove loses focus at the next frame.
func TestRemovedElementLosesFocus(t *testing.T) {
	a := newActPage(t, `<div id="d"><input type="checkbox" id="c"></div>`)
	var got []string
	for _, typ := range []string{"blur", "focusout"} {
		a.on("c", typ, func(e *Event) { got = append(got, e.Type) })
	}
	c := a.id("c")
	a.Focus(c, FocusOptions{})
	a.Tree().Remove(c)
	a.Frame()
	a.check("events", got, []string{"blur", "focusout"})
	a.check("focused", a.Focused(), NoNode)
}

// A click whose listener removes what was under the pointer leaves the
// pointer over its parent: the over events go there, with the parent as where
// the pointer came from and, the removal having happened on a release, that
// release's button. Nothing is sent for the element that is gone.
func TestRemovedElementUnderPointer(t *testing.T) {
	for _, route := range []string{"tree", "document"} {
		t.Run(route, func(t *testing.T) {
			a := newActPage(t, `<div id="d" style="width:100px;height:40px"><span id="s">span</span></div>`)
			var got []string
			for _, typ := range []string{"pointerover", "pointerout", "mouseover", "mouseout"} {
				a.AddEventListener(NodeWindow, typ, func(e *Event) {
					id, _ := a.Tree().Attr(e.Target, "id")
					got = append(got, fmt.Sprint(e.Type, ":", id, ":", e.RelatedTarget == e.Target, ":", e.Button))
				}, ListenerOptions{Capture: true})
			}
			s := a.id("s")
			a.on("s", "click", func(*Event) {
				if route == "tree" {
					a.Tree().Remove(s)
					return
				}
				ed := a.Document().Edit()
				if err := ed.Remove(a.Document().ElementByID("s")); err != nil {
					t.Fatal(err)
				}
				cs := ed.Commit()
				if _, err := a.Update(cs.New, cs); err != nil {
					t.Fatal(err)
				}
			})
			a.click("s", -1, 0, false)
			got = nil
			a.Frame()
			a.check("events", got, []string{"pointerover:d:true:0", "mouseover:d:true:0"})
			a.check("hovered", a.Hovered(a.id("d")), true)
		})
	}
}

// A key press that removes what is under a still pointer crosses straight to
// what is there now, with no button, whatever was clicked before.
func TestElementUnderPointerRemovedByKey(t *testing.T) {
	for _, route := range []string{"tree", "document"} {
		t.Run(route, func(t *testing.T) {
			a := newActPage(t, `<div id="w"><div id="a">one</div><div id="b">two</div></div>`)
			var got []string
			for _, typ := range []string{"pointerover", "pointerout", "mouseover", "mouseout"} {
				a.AddEventListener(NodeWindow, typ, func(e *Event) {
					id, _ := a.Tree().Attr(e.Target, "id")
					got = append(got, fmt.Sprint(e.Type, ":", id, ":", e.Button))
				}, ListenerOptions{Capture: true})
			}
			first := a.id("a")
			a.on("a", "keydown", func(*Event) {
				if route == "tree" {
					a.Tree().Remove(first)
					return
				}
				ed := a.Document().Edit()
				if err := ed.Remove(a.Document().ElementByID("a")); err != nil {
					t.Fatal(err)
				}
				cs := ed.Commit()
				if _, err := a.Update(cs.New, cs); err != nil {
					t.Fatal(err)
				}
			})
			a.click("a", -1, 0, false)
			a.Frame()
			got = nil
			a.Tree().SetAttr(first, "tabindex", "0")
			a.Focus(first, FocusOptions{})
			a.KeyDown(KeyInput{Key: "Delete"})
			a.Frame()
			a.check("events", got, []string{"pointerover:b:-1", "mouseover:b:0"})
		})
	}
}
