package pdf_test

import (
	"fmt"
	"strings"
	"testing"

	"recursiveai.org/go/onerender/pdf"
	"recursiveai.org/go/onerender/render"
)

var fuzzOpts = render.PDFOptions{File: pdf.Options{Page: pdf.PageSetup{Width: 300, Height: 200, Margin: [4]float64{10, 10, 10, 10}}, MaxPages: 50}, Outline: &render.OutlineOptions{}}

func FuzzHTML(f *testing.F) {
	f.Add(sample)
	f.Add(`<div style="opacity:.5;filter:blur(2px);box-shadow:3px 3px 5px red"><img src="x.png" alt="a"></div>`)
	f.Add(`<style>@page{size:200px 100px;margin:10px}</style><table><tr><th>a<td>b</table><p style="break-before:page">x`)
	f.Add(`<ol><li>a<li>b</ol><a href="#z">z</a><svg width=10 height=10><rect width=5 height=5 /></svg><p id=z>z`)
	f.Fuzz(func(t *testing.T, html string) {
		if len(html) > 1<<14 {
			return
		}
		a, _, err := render.PDFBytes(html, "", render.Options{}, fuzzOpts)
		if err != nil {
			return
		}
		b, _, _ := render.PDFBytes(html, "", render.Options{}, fuzzOpts)
		if string(a) != string(b) {
			t.Fatal("output is not deterministic")
		}
	})
}

func benchDoc(rows int) string {
	var b strings.Builder
	b.WriteString(`<html lang="en"><title>Bench</title><style>body{font:14px "Liberation Sans"}td,th{padding:2px 6px;border:1px solid #888}</style><h1>Report</h1><table><thead><tr><th>#<th>Name<th>Value</thead><tbody>`)
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&b, "<tr><td>%d<td>Row number %d<td>%d.%02d", i, i, i*7, i%100)
	}
	b.WriteString("</tbody></table>")
	return b.String()
}

func BenchmarkInvoicePage(b *testing.B) {
	doc := benchDoc(12)
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := bytesOf(doc, "", pdf.Options{Page: pdf.Letter}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReport50Pages(b *testing.B) {
	doc := benchDoc(1500)
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := bytesOf(doc, "", pdf.Options{Page: pdf.Letter}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTable10kRows(b *testing.B) {
	doc := benchDoc(10000)
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := bytesOf(doc, "", pdf.Options{Page: pdf.Letter}); err != nil {
			b.Fatal(err)
		}
	}
}
