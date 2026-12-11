package onerender

import "testing"

// A key marked TextFollows reports the press and edits nothing; the text that
// follows edits once, and is dropped when the page cancelled the key.
func TestKeyTextFollowsCancelledDropsText(t *testing.T) {
	p := newTestPage(t, `<input id=f>`, 300, 100)
	f := byID(t, p, "f")
	p.Focus(f, FocusOptions{})
	var keydowns, inputs int
	p.AddEventListener(f, "keydown", func(e *Event) {
		keydowns++
		if e.Key == "x" {
			e.PreventDefault()
		}
	}, ListenerOptions{})
	p.AddEventListener(f, "input", func(e *Event) { inputs++ }, ListenerOptions{})
	val := func() string { st, _ := p.State(f); return st.Value }
	p.KeyDown(KeyInput{Key: "a", TextFollows: true})
	if val() != "" {
		t.Fatalf("the key edited the field: %q", val())
	}
	p.InsertText("a")
	p.KeyUp(KeyInput{Key: "a"})
	p.KeyDown(KeyInput{Key: "x", TextFollows: true})
	p.InsertText("x")
	p.KeyUp(KeyInput{Key: "x"})
	// the next, uncancelled text is not dropped
	p.KeyDown(KeyInput{Key: "b", TextFollows: true})
	p.InsertText("b")
	if val() != "ab" || keydowns != 3 || inputs != 2 {
		t.Fatalf("value %q keydowns %d inputs %d, want ab 3 2", val(), keydowns, inputs)
	}
}
