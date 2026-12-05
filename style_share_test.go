package onerender

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

func init() {
	styleClassSame = func(a, b *Style) bool { return sameValue(reflect.ValueOf(a), reflect.ValueOf(b), 0) }
}

// sameValue is a deep comparison in which NaN equals NaN and unexported
// fields count.
func sameValue(a, b reflect.Value, depth int) bool {
	if depth > 64 {
		return true
	}
	switch a.Kind() {
	case reflect.Float32, reflect.Float64:
		x, y := a.Float(), b.Float()
		return x == y || math.IsNaN(x) && math.IsNaN(y)
	case reflect.Pointer, reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return sameValue(a.Elem(), b.Elem(), depth+1)
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			// src is the back-reference to the computed style the values
			// came from; it is not a computed value itself.
			if a.Type().Field(i).Name == "src" {
				continue
			}
			if !sameValue(a.Field(i), b.Field(i), depth+1) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		fallthrough
	case reflect.Array:
		for i := 0; i < a.Len(); i++ {
			if !sameValue(a.Index(i), b.Index(i), depth+1) {
				return false
			}
		}
		return true
	case reflect.Map:
		if a.Len() != b.Len() {
			return false
		}
		for _, k := range a.MapKeys() {
			bv := b.MapIndex(k)
			if !bv.IsValid() || !sameValue(a.MapIndex(k), bv, depth+1) {
				return false
			}
		}
		return true
	case reflect.String:
		return a.String() == b.String()
	case reflect.Bool:
		return a.Bool() == b.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return a.Int() == b.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return a.Uint() == b.Uint()
	case reflect.Func:
		return a.IsNil() == b.IsNil()
	}
	return true
}

// Rows that look alike share a class, and a change to a parent's style gives
// its children the new parent's class, not the old one's.
func TestStyleClassesShareAndFollowParents(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<style>.a{color:red}.b{color:blue}td{padding:2px}</style><table id=t class=a>`)
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&sb, `<tr><td>%d<td>x</tr>`, i)
	}
	sb.WriteString(`</table>`)
	p := newTestPage(t, sb.String(), 400, 300)
	if n := len(p.classes); n > 12 {
		t.Errorf("%d style classes for a table of identical rows", n)
	}
	tb := byID(t, p, "t")
	td := func() *Style {
		c := p.Tree().FirstChild(p.Tree().FirstChild(p.Tree().FirstChild(tb)))
		return p.Tree().Style(c)
	}
	if td().Color != (Color{R: 1, A: 1}) {
		t.Fatalf("cells are %v, want red", td().Color)
	}
	// edit through the document: the table's class changes
	doc := p.doc
	ed := doc.Edit()
	if err := ed.SetAttribute(p.DOMNode(tb), "class", "b"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	if td().Color != (Color{B: 1, A: 1}) {
		t.Fatalf("after the edit cells are %v, want blue", td().Color)
	}
}
