package main

import (
	"html"
	"regexp"
	"strings"
)

var (
	xmlLangRe = regexp.MustCompile(`(?is)\sxml:lang\s*=\s*("[^"]*"|'[^']*')`)
	langAttr  = regexp.MustCompile(`(?is)\slang\s*=`)
)

var voidElements = map[string]bool{
	"area": true, "base": true, "basefont": true, "bgsound": true, "br": true, "col": true,
	"embed": true, "frame": true, "hr": true, "img": true, "input": true, "keygen": true,
	"link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true,
}

// xhtmlToHTML rewrites the XML surface syntax of an .xht document so that an
// HTML parser reads it as the suite's browsers read the XML: CDATA sections
// become their character data (verbatim inside style and script, escaped
// elsewhere), an empty-element tag on a non-void element becomes a start and
// an end tag, and the XML declaration and other processing instructions are
// dropped. Further, an XML document is never in quirks mode, so whatever
// doctype it has is replaced by the HTML one, and xml:lang says the language
// as lang does in HTML. It is not an XML parser: nothing is checked for
// well-formedness.
func xhtmlToHTML(s string) string {
	var out strings.Builder
	out.Grow(len(s) + 16)
	out.WriteString("<!DOCTYPE html>")
	raw := "" // the open style or script element, whose text is not escaped
	i := 0
	for i < len(s) {
		c := s[i]
		if c != '<' {
			j := strings.IndexByte(s[i:], '<')
			if j < 0 {
				j = len(s) - i
			}
			text := s[i : i+j]
			if raw != "" {
				// XML reads the text of a style or script element as
				// character data with entities; HTML leaves it raw.
				text = html.UnescapeString(text)
			}
			out.WriteString(text)
			i += j
			continue
		}
		rest := s[i:]
		switch {
		case strings.HasPrefix(rest, "<![CDATA["):
			end := strings.Index(rest, "]]>")
			body := rest[len("<![CDATA["):]
			n := len(rest)
			if end >= 0 {
				body = rest[len("<![CDATA["):end]
				n = end + 3
			}
			if raw != "" {
				out.WriteString(body)
			} else {
				out.WriteString(strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(body))
			}
			i += n
		case strings.HasPrefix(rest, "<!--"):
			end := strings.Index(rest[4:], "-->")
			n := len(rest)
			if end >= 0 {
				n = 4 + end + 3
			}
			if raw == "" {
				out.WriteString(rest[:n])
			}
			// In XML a comment inside style or script is a comment node, not
			// part of the element's text, so it is dropped there.
			i += n
		case len(rest) >= 9 && asciiFold(rest[:9]) == "<!doctype":
			// An XML document is in no-quirks mode whatever its doctype.
			i += tagEnd(rest)
		case strings.HasPrefix(rest, "<?"):
			end := strings.Index(rest, "?>")
			if end < 0 {
				i = len(s)
			} else {
				i += end + 2
			}
		case raw != "":
			// Inside style or script only the matching end tag matters.
			if len(rest) > 2+len(raw) && rest[1] == '/' && asciiFold(rest[2:2+len(raw)]) == raw {
				raw = ""
				end := tagEnd(rest)
				out.WriteString(rest[:end])
				i += end
			} else {
				out.WriteByte('<')
				i++
			}
		default:
			end := tagEnd(rest)
			tag := rest[:end]
			name := tagName(tag)
			if name != "" && tag[1] != '/' && strings.Contains(tag, "xml:lang") && !langAttr.MatchString(tag) {
				if m := xmlLangRe.FindStringSubmatch(tag); m != nil {
					at := strings.Index(tag, m[0]) + len(m[0])
					tag = tag[:at] + ` lang=` + m[1] + tag[at:]
				}
			}
			if len(tag) >= 2 && tag[len(tag)-2] == '/' && tag[len(tag)-1] == '>' && name != "" && tag[1] != '/' && !voidElements[name] {
				out.WriteString(strings.TrimRight(tag[:len(tag)-2], " \t\r\n"))
				out.WriteString("></" + name + ">")
			} else {
				out.WriteString(tag)
				if (name == "pre" || name == "textarea" || name == "listing") && tag[1] != '/' && !strings.HasSuffix(tag, "/>") {
					if strings.HasPrefix(s[i+end:], "\n") || strings.HasPrefix(s[i+end:], "\r\n") {
						out.WriteString("\n")
					}
				}
				if (name == "style" || name == "script") && tag[1] != '/' && !strings.HasSuffix(tag, "/>") {
					raw = name
				}
			}
			i += end
		}
	}
	return out.String()
}

// tagEnd returns the length of the markup tag at the start of s, skipping
// quoted attribute values.
func tagEnd(s string) int {
	var quote byte
	for i := 1; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return i + 1
		}
	}
	return len(s)
}

// tagName returns the folded element name of a start or end tag, "" for
// anything else (a doctype, say).
func tagName(tag string) string {
	i := 1
	if i < len(tag) && tag[i] == '/' {
		i++
	}
	j := i
	for j < len(tag) {
		c := tag[j]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '/' || c == '>' {
			break
		}
		j++
	}
	n := tag[i:j]
	if n == "" || n[0] == '!' {
		return ""
	}
	return asciiFold(n)
}
