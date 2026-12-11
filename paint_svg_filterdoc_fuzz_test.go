package onerender

import "testing"

func FuzzFilterStartTag(f *testing.F) {
	f.Add(`<svg><filter id="b" x="0" y='1' width=2></filter></svg>`, "b")
	f.Add(`<filter id="a"`, "a")
	f.Add(`<filter  =" ' <filter id=">`, "")
	f.Fuzz(func(t *testing.T, doc, id string) {
		attrs, ok := filterStartTag(doc, id)
		if ok && attrs["id"] != id {
			t.Fatalf("found %q for id %q", attrs["id"], id)
		}
		if _, ok2 := filterStartTag(doc, id); ok2 != ok {
			t.Fatal("not deterministic")
		}
	})
}

func TestFilterStartTagReadsAttributes(t *testing.T) {
	doc := `<?xml version="1.0"?><svg xmlns="x"><defs><filter id="a" x="1"/><filter  id='b' x = "-10%" width="120%" color-interpolation-filters='sRGB'><feFlood/></filter></defs></svg>`
	a, ok := filterStartTag(doc, "b")
	if !ok || a["x"] != "-10%" || a["width"] != "120%" || a["color-interpolation-filters"] != "sRGB" {
		t.Fatalf("attributes of b = %v, %v", a, ok)
	}
	if a, ok := filterStartTag(doc, "a"); !ok || a["x"] != "1" {
		t.Fatalf("attributes of a = %v, %v", a, ok)
	}
	if _, ok := filterStartTag(doc, "c"); ok {
		t.Fatal("found a filter that is not there")
	}
}
