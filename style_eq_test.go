package onerender

import (
	"reflect"
	"testing"
	"unsafe"
)

// TestStyleEqSeesEveryField changes each field of a zero Style, one at a
// time, and checks that styleEq notices. It fails after Style grows a field
// until style_eq.go is regenerated (see TestGenerateStyleEq).
func TestStyleEqSeesEveryField(t *testing.T) {
	var zero, s Style
	depth := map[reflect.Type]int{}
	check := func(path string) {
		t.Helper()
		if styleEq(&zero, &s) {
			t.Errorf("styleEq misses a change of %s", path)
		}
	}
	var visit func(v reflect.Value, path string)
	visit = func(v reflect.Value, path string) {
		switch v.Kind() {
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				if n := v.Type().Field(i).Name; v.Type() == reflect.TypeOf(Style{}) && (n == "src" || n == "srcDPR") {
					continue // the computed style a Style was read from is a source, not a value
				}
				f := v.Field(i)
				f = reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
				visit(f, path+"."+v.Type().Field(i).Name)
			}
		case reflect.Array:
			for i := 0; i < v.Len(); i++ {
				visit(v.Index(i), path+"[]")
			}
		case reflect.Slice:
			old := v.Interface()
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
			check(path + " length")
			visit(v.Index(0), path+"[]")
			v.Set(reflect.ValueOf(old))
		case reflect.Ptr:
			if depth[v.Type()] >= 2 {
				return
			}
			depth[v.Type()]++
			v.Set(reflect.New(v.Type().Elem()))
			check(path + " set")
			visit(v.Elem(), path+"*")
			v.Set(reflect.Zero(v.Type()))
			depth[v.Type()]--
		case reflect.String:
			v.SetString("x")
			check(path)
			v.SetString("")
		case reflect.Bool:
			v.SetBool(true)
			check(path)
			v.SetBool(false)
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			v.SetInt(1)
			check(path)
			v.SetInt(0)
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			v.SetUint(1)
			check(path)
			v.SetUint(0)
		case reflect.Float32, reflect.Float64:
			v.SetFloat(1)
			check(path)
			v.SetFloat(0)
		default:
			t.Fatalf("%s: kind %v", path, v.Kind())
		}
	}
	visit(reflect.ValueOf(&s).Elem(), "Style")
}
