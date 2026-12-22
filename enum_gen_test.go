package onerender

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/constant"
	"go/format"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// enumStringFile is the generated file.
const enumStringFile = "enum_string.go"

// enumPrefix lists the types whose constants do not start with the type's name;
// the name is stripped before the constant is spelled as a keyword.
var enumPrefix = map[string]string{
	"AlignKind":            "Align",
	"BorderStyle":          "Border",
	"BoxKind":              "Box",
	"BreakValue":           "Break",
	"ClipShapeKind":        "ClipShape",
	"EventPhase":           "Phase",
	"FillRule":             "Fill",
	"FilterKind":           "Filter",
	"FlexDirection":        "Flex",
	"FontCaps":             "Caps",
	"FontSizeAdjustMetric": "FontSizeAdjust",
	"FragmentKind":         "Frag",
	"FragmentationKind":    "Fragment",
	"GridBreadthKind":      "Grid",
	"GridLineKind":         "GridLine",
	"LengthKind":           "Length",
	"MaskMode":             "Mask",
	"MediaNetworkState":    "Media",
	"MediaReadyState":      "Media",
	"NodeKind":             "Node",
	"PackageKind":          "Package",
	"PaintKind":            "Paint",
	"PathVerb":             "Verb",
	"PointerAction":        "Pointer",
	"PointerType":          "Pointer",
	"RadialExtent":         "Extent",
	"Sampling":             "Sample",
	"ScrollbarMode":        "Scrollbars",
	"SizeKeyword":          "Size",
	"TextAutospace":        "Autospace",
	"VerticalAlignKind":    "VerticalAlign",
	"WheelMode":            "Wheel",
}

// enumSkip lists integer types that are bit sets or counts, not enumerations.
var enumSkip = map[string]bool{
	"Containment": true, "NodeStates": true, "ControlStates": true, "ModifierKeys": true, "Modifiers": true,
	"ValidityFlags": true, "ItemID": true, "NodeID": true, "ScrollbarGutter": true,
	"MediaMenuFeatures": true, "PointerCapabilities": true,
}

// TestGenerateEnumString writes enum_string.go: a String method for every
// exported integer type in the package that is a dense enumeration (constants
// that count up from 0 or 1) and has no String method of its own. A constant
// is spelled as the keyword it stands for, the type's name taken off and the
// rest in lower-case kebab form (ComputedStyle values read as CSS writes
// them). Run it after adding or renaming an enumeration:
//
//	GEN_ENUM_STRING=1 go test -run TestGenerateEnumString .
//
// TestEnumStringIsCurrent fails until it has been run.
func TestGenerateEnumString(t *testing.T) {
	if os.Getenv("GEN_ENUM_STRING") == "" {
		t.Skip("set GEN_ENUM_STRING=1 to regenerate " + enumStringFile)
	}
	if err := os.WriteFile(enumStringFile, generateEnumString(t), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEnumStringIsCurrent(t *testing.T) {
	have, err := os.ReadFile(enumStringFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(have, generateEnumString(t)) {
		t.Fatalf("%s is out of date: run GEN_ENUM_STRING=1 go test -run TestGenerateEnumString .", enumStringFile)
	}
}

// kebab spells an identifier as a lower-case hyphenated keyword: InlineBlock
// is inline-block, SVG is svg, H1 is h1.
func kebab(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		upper := r >= 'A' && r <= 'Z'
		if upper && i > 0 {
			prev := rs[i-1]
			prevUpper := prev >= 'A' && prev <= 'Z'
			nextLower := i+1 < len(rs) && rs[i+1] >= 'a' && rs[i+1] <= 'z'
			if !prevUpper && !(prev >= '0' && prev <= '9') || prevUpper && nextLower {
				b.WriteByte('-')
			}
		}
		if upper {
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func generateEnumString(t *testing.T) []byte {
	t.Helper()
	fset := token.NewFileSet()
	matches, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, m := range matches {
		if strings.HasSuffix(m, "_test.go") || m == enumStringFile {
			continue
		}
		f, err := parser.ParseFile(fset, m, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	// Imports are not resolved: the enumerations need nothing from them, and
	// errors about them are ignored.
	conf := types.Config{Importer: importer.Default(), Error: func(error) {}, FakeImportC: true}
	pkg, _ := conf.Check("recursiveai.org/go/onerender", fset, files, nil)

	type enum struct {
		name   string
		lo     int64
		consts []string
		names  []string
	}
	var enums []enum
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || !tn.Exported() || enumSkip[name] {
			continue
		}
		named, ok := tn.Type().(*types.Named)
		if !ok {
			continue
		}
		if b, ok := named.Underlying().(*types.Basic); !ok || b.Info()&types.IsInteger == 0 {
			continue
		}
		hasString := false
		for i := 0; i < named.NumMethods(); i++ {
			if named.Method(i).Name() == "String" {
				hasString = true
			}
		}
		if hasString {
			continue
		}
		byVal := map[int64]string{}
		for _, cn := range scope.Names() {
			c, ok := scope.Lookup(cn).(*types.Const)
			if !ok || !c.Exported() || !types.Identical(c.Type(), named) {
				continue
			}
			v, ok := constant.Int64Val(c.Val())
			if !ok {
				continue
			}
			if _, dup := byVal[v]; !dup {
				byVal[v] = cn
			}
		}
		if len(byVal) < 2 {
			continue
		}
		var vals []int64
		for v := range byVal {
			vals = append(vals, v)
		}
		sort.Slice(vals, func(i, j int) bool { return vals[i] < vals[j] })
		if (vals[0] != 0 && vals[0] != 1) || vals[len(vals)-1]-vals[0] != int64(len(vals)-1) {
			continue // a bit set, or sparse
		}
		prefix := enumPrefix[name]
		if prefix == "" {
			prefix = name
		}
		e := enum{name: name, lo: vals[0]}
		for _, v := range vals {
			cn := byVal[v]
			e.consts = append(e.consts, cn)
			kw := strings.TrimPrefix(cn, prefix)
			if kw == "" {
				kw = cn
			}
			e.names = append(e.names, kebab(kw))
		}
		enums = append(enums, e)
	}
	sort.Slice(enums, func(i, j int) bool { return enums[i].name < enums[j].name })

	var out bytes.Buffer
	out.WriteString("// Code generated by TestGenerateEnumString; DO NOT EDIT.\n\npackage onerender\n\nimport \"strconv\"\n\n")
	for _, e := range enums {
		fmt.Fprintf(&out, "var %sNames = [...]string{", lowerFirst(e.name))
		for i, n := range e.names {
			if i > 0 {
				out.WriteString(", ")
			}
			fmt.Fprintf(&out, "%q", n)
		}
		out.WriteString("}\n\n")
		fmt.Fprintf(&out, "// String returns the keyword the value stands for, as CSS or the DOM spells it,\n// or %s(n) for a value outside the enumeration.\n", e.name)
		fmt.Fprintf(&out, "func (v %s) String() string {\n", e.name)
		if e.lo == 0 {
			fmt.Fprintf(&out, "\tif int64(v) >= 0 && int64(v) < int64(len(%sNames)) {\n\t\treturn %sNames[v]\n\t}\n", lowerFirst(e.name), lowerFirst(e.name))
		} else {
			fmt.Fprintf(&out, "\tif int64(v) >= %d && int64(v) < %d {\n\t\treturn %sNames[int64(v)-%d]\n\t}\n", e.lo, e.lo+int64(len(e.names)), lowerFirst(e.name), e.lo)
		}
		fmt.Fprintf(&out, "\treturn \"%s(\" + strconv.FormatInt(int64(v), 10) + \")\"\n}\n\n", e.name)
	}
	b, err := format.Source(out.Bytes())
	if err != nil {
		t.Fatal(err, out.String())
	}
	return b
}

func lowerFirst(s string) string { return strings.ToLower(s[:1]) + s[1:] }
