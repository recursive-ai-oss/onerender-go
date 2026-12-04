package onerender

import (
	"math"
	"strings"
	"testing"
)

func FuzzParseContent(f *testing.F) {
	for _, s := range []string{
		`"a" counter(x) counters(y, ".") attr(href) open-quote`,
		`url(a.png) "b" no-close-quote`,
		`"\201C" "\\" "unterminated`,
		`counters(a, "\"", upper-roman) counter(b, lower-greek)`,
		`attr(data-x type(<string>)) / "alt"`,
		`counter(`, `)`, `"`, `\`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		items, ok := parseContent(s)
		items2, ok2 := parseContent(s)
		if ok != ok2 || len(items) != len(items2) {
			t.Fatal("parseContent is not deterministic")
		}
		parseCounterOps(s)
		parseQuotes(s)
		readCSSString(s)
		contentSplitArgs(s)
	})
}

func FuzzCounterText(f *testing.F) {
	for _, n := range []int{0, 1, -1, 27, 1994, 3999, 4000, 1 << 20, math.MaxInt32, math.MinInt32} {
		for _, st := range []string{"decimal", "lower-roman", "upper-alpha", "hebrew", "cjk-ideographic", "armenian", "disc", "lower-greek", "nonsense"} {
			f.Add(n, st)
		}
	}
	f.Fuzz(func(t *testing.T, n int, style string) {
		a, ok := counterValueText(n, style)
		b, ok2 := counterValueText(n, style)
		if a != b || ok != ok2 {
			t.Fatal("counterValueText is not deterministic")
		}
		if len(a) > 1<<12 {
			t.Fatalf("counter text of %d is %d bytes long", n, len(a))
		}
	})
}

func FuzzGeneratedLayout(f *testing.F) {
	f.Add(`<ol><li>a<ol><li>b</li></ol></li></ol><q>x<q>y</q></q><p>text</p>`, `ol{counter-reset:n}li{counter-increment:n}li::before{content:counters(n,".") " "}q{quotes:"<" ">"}p::first-letter{float:left;font-size:3em}p::first-line{font-weight:bold}`, 300.0, 200.0)
	f.Add(`<div class=c><p>a</p><p>b</p><h2>c</h2><p>d</p></div>`, `.c{columns:3;column-fill:auto;height:50px;orphans:5;widows:5}h2{column-span:all}p{break-inside:avoid;box-decoration-break:clone;border:3px solid;padding:4px}`, 400.0, 300.0)
	f.Add(`<div>x</div>`, `div::before,div::after{content:counter(a) counter(b) attr(id) open-quote;counter-increment:a 2147483647 b -2147483648;display:list-item}div{counter-reset:a 2147483647}`, 100.0, 100.0)
	f.Add(`<span>x</span>`, `span::before{content:"a";float:left;position:absolute;display:block}span::first-letter{display:flex;position:fixed;float:right}`, 50.0, 50.0)
	f.Fuzz(func(t *testing.T, html, css string, w, h float64) {
		if math.IsNaN(w) || math.IsNaN(h) || math.IsInf(w, 0) || math.IsInf(h, 0) {
			return
		}
		src := "<style>" + css + "</style>" + html
		p := fuzzPage(t, src, w, h)
		if p == nil {
			return
		}
		p.Layout()
		checkGeometry(t, p)
		first := dumpGeometry(p)
		q := fuzzPage(t, src, w, h)
		q.Layout()
		if dumpGeometry(q) != first {
			t.Fatal("two pages from the same input differ")
		}
	})
}

func FuzzCounterStyleRule(f *testing.F) {
	for _, s := range []string{
		`system: cyclic; symbols: "a" "b"`,
		`system: symbolic; symbols: "*"; negative: "(" ")"; pad: 3 "0"`,
		`system: additive; additive-symbols: 1000 M, 1 I; range: 1 infinite`,
		`system: fixed 99999999999999999999; symbols: a b`,
		`system: extends x; suffix: "\`, `range: infinite infinite, 5 1`, `pad: 99999999 "ab"`,
	} {
		f.Add(s, int64(7))
	}
	f.Fuzz(func(t *testing.T, body string, n int64) {
		u, ok := parseCounterStyleRule("s", func(yield func(string, string) bool) {
			for _, d := range strings.Split(body, ";") {
				k, v, _ := strings.Cut(d, ":")
				if !yield(strings.TrimSpace(k), v) {
					return
				}
			}
		})
		if !ok {
			return
		}
		cs := &counterStyleSet{by: map[string]*userCounterStyle{"s": u, "x": u}}
		a, _ := cs.text(int(n), "s")
		b, _ := cs.text(int(n), "s")
		if a != b {
			t.Fatal("counter style text is not deterministic")
		}
		if len(a) > 1<<14 {
			t.Fatalf("counter text is %d bytes long", len(a))
		}
	})
}
