package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onehtml/encoding"
)

// The origin documents are served from, and the port the suite's server
// uses for every scheme.
const (
	docHost = "document.invalid"
	altHost = "localhost"
	port    = "8000"
)

// asciiFold lower-cases ASCII letters only.
func asciiFold(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// env serves files of a WPT checkout the way the suite's server does.
type env struct {
	root string // the checkout
}

// resolveFile maps a URL path to a file below the checkout, refusing any
// path that leaves it.
func (e *env) resolveFile(urlPath string) (string, bool) {
	p, err := url.PathUnescape(urlPath)
	if err != nil {
		return "", false
	}
	p = path.Clean("/" + p)
	f := filepath.Join(e.root, filepath.FromSlash(p))
	rel, err := filepath.Rel(e.root, f)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return f, true
}

// headers holds the response headers of one served file, names folded to
// lower case.
type headers map[string]string

// fileHeaders reads the `<file>.headers` file, if any.
func fileHeaders(file string) headers {
	b, err := os.ReadFile(file + ".headers")
	if err != nil {
		return nil
	}
	h := headers{}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimRight(line, "\r")
		name, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		h[asciiFold(strings.TrimSpace(name))] = strings.TrimSpace(val)
	}
	return h
}

// pipeHeaders applies the header(name,value) pipes of a query.
func pipeHeaders(query string, h headers) headers {
	for _, part := range strings.Split(query, "&") {
		v, ok := strings.CutPrefix(part, "pipe=")
		if !ok {
			continue
		}
		v, _ = url.QueryUnescape(v)
		for _, p := range splitPipes(v) {
			args, ok := strings.CutPrefix(p, "header(")
			if !ok {
				continue
			}
			args = strings.TrimSuffix(args, ")")
			name, val, ok := strings.Cut(args, ",")
			if !ok {
				continue
			}
			if h == nil {
				h = headers{}
			}
			h[asciiFold(strings.TrimSpace(name))] = strings.TrimSpace(val)
		}
	}
	return h
}

// splitPipes splits a pipe expression at '|' outside parentheses.
func splitPipes(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case '|':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

var subRe = regexp.MustCompile(`\{\{([^{}]*)\}\}`)

// substitute expands the {{...}} variables of a `.sub.` file. urlPath and
// query describe the request, for the location variables.
func substitute(src []byte, urlPath, query string) []byte {
	loc := map[string]string{
		"scheme": "https", "host": docHost + ":" + port, "hostname": docHost,
		"port": port, "path": urlPath, "pathname": urlPath,
		"query": "", "search": "", "hash": "",
		"server": "https://" + docHost + ":" + port,
	}
	if query != "" {
		loc["query"] = "?" + query
		loc["search"] = "?" + query
		loc["path"] = urlPath + "?" + query
	}
	return subRe.ReplaceAllFunc(src, func(m []byte) []byte {
		expr := strings.TrimSpace(string(m[2 : len(m)-2]))
		if strings.HasPrefix(expr, "uuid(") {
			sum := sha256.Sum256([]byte(urlPath))
			return []byte(fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16]))
		}
		name, keys := splitKeys(expr)
		switch name {
		case "host":
			return []byte(docHost)
		case "domains":
			if len(keys) == 1 {
				if keys[0] == "" {
					return []byte(docHost)
				}
				return []byte(keys[0] + "." + docHost)
			}
		case "hosts":
			if len(keys) == 2 {
				base := docHost
				if keys[0] == "alt" {
					base = altHost
				}
				if keys[1] == "" {
					return []byte(base)
				}
				return []byte(keys[1] + "." + base)
			}
		case "ports":
			return []byte(port)
		case "location":
			if len(keys) == 1 {
				return []byte(loc[keys[0]])
			}
		}
		return nil
	})
}

// splitKeys splits `name[a][b]` into the name and its bracketed keys.
func splitKeys(expr string) (string, []string) {
	name, rest, _ := strings.Cut(expr, "[")
	if rest == "" && !strings.Contains(expr, "[") {
		return expr, nil
	}
	var keys []string
	for _, k := range strings.Split("["+rest, "][") {
		keys = append(keys, strings.Trim(k, "[]"))
	}
	return name, keys
}

// serve returns what a request for urlPath?query yields: the file bytes
// after `.sub` substitution, and its response headers.
func (e *env) serve(urlPath, query string) ([]byte, headers, bool) {
	file, ok := e.resolveFile(urlPath)
	if !ok {
		return nil, nil, false
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, false
	}
	if strings.Contains(path.Base(file), ".sub.") {
		b = substitute(b, urlPath, query)
	}
	return b, pipeHeaders(query, fileHeaders(file)), true
}

var headTagRe = regexp.MustCompile(`(?i)<head(\s[^>]*)?>`)

// decodeDocument turns a served document into the UTF-8 text the renderer is
// given. The transport charset (from the headers) outranks a byte order mark's
// absence and a <meta>, as in a browser. The result starts with a UTF-8 byte
// order mark so that the renderer's own parser does not decode it a second
// time from a <meta> it finds in the text. A Content-Language header becomes
// the equivalent <meta> pragma.
func decodeDocument(b []byte, h headers, xml bool) (string, encoding.Encoding) {
	opts := []onehtml.ParseOption{onehtml.WithContentType(h["content-type"])}
	if xml {
		opts = append(opts, onehtml.WithDefaultEncoding("utf-8"))
	}
	sn := onehtml.SniffEncoding(b, opts...)
	enc, ok := encoding.Lookup(sn.Encoding)
	if !ok {
		enc = encoding.UTF8
	}
	res, err := enc.Decode(b)
	text := string(b)
	if err == nil {
		text = res.Text
	}
	if xml {
		text = xhtmlToHTML(text)
	}
	if lang := h["content-language"]; lang != "" {
		meta := `<meta http-equiv="content-language" content="` + strings.NewReplacer(`"`, "&quot;", "&", "&amp;").Replace(lang) + `">`
		if loc := headTagRe.FindStringIndex(text); loc != nil {
			text = text[:loc[1]] + meta + text[loc[1]:]
		}
	}
	return "\uFEFF" + text, enc
}

// sheetBytes applies the style sheet encoding rules (CSS Syntax 3.2) and
// returns UTF-8 bytes with a byte order mark, which the renderer reads
// before any @charset rule: byte order mark, then the transport charset,
// then @charset, then the encoding of the linking document.
func sheetBytes(b []byte, h headers, docEnc encoding.Encoding) []byte {
	if bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}) || bytes.HasPrefix(b, []byte{0xFE, 0xFF}) || bytes.HasPrefix(b, []byte{0xFF, 0xFE}) {
		return b
	}
	enc, ok := encoding.FromContentType(h["content-type"])
	if !ok {
		if bytes.HasPrefix(b, []byte("@charset")) {
			return b
		}
		if docEnc == encoding.UTF8 {
			return b
		}
		enc = docEnc
	}
	res, err := enc.Decode(b)
	if err != nil {
		return b
	}
	return append([]byte{0xEF, 0xBB, 0xBF}, res.Text...)
}
