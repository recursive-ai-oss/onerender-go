// Command wptrender draws web-platform-tests reftest files with onerender, so
// that a judge that compares PNG files can score it beside other renderers.
//
// For every WPT-relative path listed in a file it draws the document in an
// 800 by 600 CSS px window at device scale 1 with classic scrollbars and
// writes <out>/<path>.png. A print reftest (see isPrintTest) is paginated
// instead, into 480 by 288 px pages with 48 px margins unless the document's
// @page rules say otherwise, and written as <path>.p1.png, <path>.p2.png and
// so on. A document that cannot be drawn leaves <path>.err holding the reason.
// Files already drawn are skipped, so a run can be repeated until it is done.
package main

import (
	"bufio"
	"bytes"
	"context"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onehtml/encoding"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts"
	_ "recursiveai.org/go/onerender/fonts/cjk"
	"recursiveai.org/go/onerender/render"
)

const (
	winW, winH = 800, 600
	pageW      = 480
	pageH      = 288
	pageMargin = 48
	maxPages   = 1000
)

type config struct {
	wpt        string
	out        string
	timeout    time.Duration
	extraFonts bool
	diag       string
	force      bool
}

func main() {
	var (
		list = flag.String("list", "", "file with one WPT-relative path per line")
		c    config
		jobs = flag.Int("j", 4, "documents drawn at once")
	)
	flag.StringVar(&c.wpt, "wpt", "", "the WPT checkout")
	flag.StringVar(&c.out, "out", "", "output directory")
	flag.DurationVar(&c.timeout, "timeout", 60*time.Second, "time allowed per document")
	flag.BoolVar(&c.extraFonts, "extra-fonts", true, "also install the CSSTest and ahem-extra fonts of the checkout as system fonts")
	flag.BoolVar(&c.force, "force", false, "draw files that already have output")
	flag.StringVar(&c.diag, "diag", "", "directory for <path>.diag files listing what the renderer left out (missing resources, unsupported features, missing glyphs)")
	limit := flag.Duration("budget", 0, "stop starting documents after this long (0 = no limit)")
	flag.Parse()
	if *list == "" || c.wpt == "" || c.out == "" {
		flag.Usage()
		os.Exit(2)
	}
	paths, err := readList(*list)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	e, err := newRenderer(c)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	printSet := printDocuments(c.wpt, paths)
	var todo []string
	for _, p := range paths {
		if c.force || !e.done(p, printSet[p]) {
			todo = append(todo, p)
		}
	}
	fmt.Printf("listed %d, to draw %d\n", len(paths), len(todo))
	deadline := time.Time{}
	if *limit > 0 {
		deadline = time.Now().Add(*limit)
	}
	var next, drawn, failed atomic.Int64
	var wg sync.WaitGroup
	for range max(*jobs, 1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= len(todo) || (!deadline.IsZero() && time.Now().After(deadline)) {
					return
				}
				if e.draw(todo[i], printSet[todo[i]]) {
					drawn.Add(1)
				} else {
					failed.Add(1)
				}
				if n := drawn.Load() + failed.Load(); n%500 == 0 {
					fmt.Printf("%d/%d\n", n, len(todo))
				}
			}
		}()
	}
	wg.Wait()
	fmt.Printf("drawn %d, errors %d, left %d\n", drawn.Load(), failed.Load(), int64(len(todo))-drawn.Load()-failed.Load())
	// A document that hung is abandoned, not stopped; leave with it running.
	os.Exit(0)
}

func readList(file string) ([]string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		p := strings.TrimSpace(sc.Text())
		if p == "" || strings.HasPrefix(p, "#") || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out, sc.Err()
}

type renderer struct {
	config
	env   *env
	ahem  []byte
	extra map[string][][]byte
}

func newRenderer(c config) (*renderer, error) {
	ahem, err := os.ReadFile(filepath.Join(c.wpt, "fonts", "Ahem.ttf"))
	if err != nil {
		return nil, fmt.Errorf("the checkout has no fonts/Ahem.ttf: %w", err)
	}
	r := &renderer{config: c, env: &env{root: c.wpt}, ahem: ahem}
	if c.extraFonts {
		r.extra = map[string][][]byte{}
		for _, dir := range []string{"CSSTest", "ahem-extra"} {
			ents, _ := os.ReadDir(filepath.Join(c.wpt, "fonts", dir))
			for _, ent := range ents { // sorted by name
				ext := asciiFold(filepath.Ext(ent.Name()))
				if ent.IsDir() || ext != ".ttf" && ext != ".otf" {
					continue
				}
				b, err := os.ReadFile(filepath.Join(c.wpt, "fonts", dir, ent.Name()))
				if err != nil {
					continue
				}
				face, err := onefont.Parse(b)
				if err != nil {
					continue
				}
				// A family is every file that names it, by any of its family names
				// in any language (localized names match too).
				seen := map[string]bool{}
				for _, n := range []string{face.Family(), face.Name(onefont.NameID(16))} {
					if n = asciiFold(n); n != "" && !seen[n] {
						seen[n] = true
						r.extra[n] = append(r.extra[n], b)
					}
				}
				for rec := range face.NameRecords() {
					if rec.ID != onefont.NameID(1) && rec.ID != 16 {
						continue
					}
					if n := asciiFold(rec.Value); n != "" && !seen[n] {
						seen[n] = true
						r.extra[n] = append(r.extra[n], b)
					}
				}
			}
		}
	}
	return r, nil
}

// sysFonts installs Ahem (and, on request, the other test fonts) as system
// fonts. Ahem answers only by its own name and is never a fallback.
type sysFonts struct{ r *renderer }

func (s sysFonts) Family(name string) [][]byte {
	n := asciiFold(name)
	if n == "ahem" {
		return [][]byte{s.r.ahem}
	}
	return s.r.extra[n]
}

func (s sysFonts) Fallback(rune) []byte { return nil }

// outputs

func (r *renderer) base(p string) string { return filepath.Join(r.out, filepath.FromSlash(p)) }

func (r *renderer) done(p string, pages bool) bool {
	b := r.base(p)
	if exists(b + ".err") {
		return true
	}
	if pages && !exists(b+".p1.png") {
		return false
	}
	return isPrintTest(p) || exists(b+".png")
}

func exists(f string) bool { _, err := os.Stat(f); return err == nil }

func writeAtomic(file string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

func encodePNG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// draw renders one listed file and writes its output; it reports success.
func (r *renderer) draw(p string, print bool) bool {
	type result struct {
		files map[string][]byte
		err   error
	}
	ch := make(chan result, 1)
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()
	go func() {
		defer func() {
			if v := recover(); v != nil {
				ch <- result{err: fmt.Errorf("panic: %v at %s", v, panicSite(debug.Stack()))}
			}
		}()
		files, err := r.render(ctx, p, print)
		ch <- result{files, err}
	}()
	var res result
	select {
	case res = <-ch:
	case <-time.After(r.timeout + 15*time.Second):
		res.err = fmt.Errorf("timeout: no answer after %v", r.timeout)
	}
	if res.err == nil && len(res.files) == 0 {
		res.err = fmt.Errorf("no pages")
	}
	b := r.base(p)
	for suffix, data := range res.files {
		if err := writeAtomic(b+suffix, data); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return false
		}
	}
	if res.err != nil {
		msg := res.err.Error()
		if ctx.Err() != nil {
			msg = "timeout: " + msg
		}
		if len(res.files) > 0 {
			// Something was drawn: the judge reads that, and the part that
			// failed is missing. The reason goes to the log, not to a file
			// that would mark the whole document as failed.
			fmt.Fprintf(os.Stderr, "%s: %s\n", p, msg)
			return false
		}
		_ = writeAtomic(b+".err", []byte(strings.ReplaceAll(msg, "\n", " ")+"\n"))
		return false
	}
	return true
}

// render draws one document and returns the PNG files by name suffix.
func (r *renderer) render(ctx context.Context, p string, print bool) (map[string][]byte, error) {
	urlPath := "/" + p
	var html string
	docEnc := encoding.UTF8
	if p == "about:blank" {
		// A reference may be the empty page.
		urlPath = "/blank.html"
	} else {
		data, h, ok := r.env.serve(urlPath, "")
		if !ok {
			return nil, fmt.Errorf("file not found")
		}
		xml := strings.HasSuffix(p, ".xht") || strings.HasSuffix(p, ".xhtml")
		html, docEnc = decodeDocument(data, h, xml)
	}
	fonts := onerender.NewRegisteredFonts()
	fonts.SetSystemFonts(sysFonts{r})
	linkCharsets := linkCharsetMap(html, path.Dir(urlPath))
	linked := linkedSheets(html, path.Dir(urlPath))
	opts := render.Options{
		Width: winW, Height: winH, DevicePixelRatio: 1,
		Fonts: fonts, ClassicScrollbars: true, Scripting: true, XML: strings.HasSuffix(p, ".xht") || strings.HasSuffix(p, ".xhtml"),
		BaseURL:   "https://" + docHost + urlPath,
		Documents: func(u string) (string, bool) { return r.document(u) },
		Resources: func(u string) ([]byte, bool) {
			pu, err := parseURL(u)
			if err != nil {
				return nil, false
			}
			b, h, ok := r.env.serve(pu.path, pu.query)
			if !ok {
				return nil, false
			}
			if linked[pu.path] && (strings.HasPrefix(h["content-type"], "text/plain") || h["content-type"] == "" && asciiFold(path.Ext(pu.path)) == ".txt") {
				// A style sheet sent as text/plain is not CSS in a document in
				// standards mode (HTML Standard, fetching and processing a
				// linked resource), so it is ignored.
				return nil, false
			}
			if strings.HasSuffix(pu.path, ".css") || strings.HasPrefix(h["content-type"], "text/css") {
				env := docEnc
				if e, ok := linkCharsets[pu.path]; ok {
					env = e // the link's charset attribute is the sheet's environment encoding
				}
				b = sheetBytes(b, h, env)
			}
			return b, true
		},
	}
	files := map[string][]byte{}
	var firstErr error
	seen := map[string]bool{}
	var diags []string
	opts.Diagnose = func(d onerender.Diagnostic) {
		if s := d.String(); !seen[s] && len(diags) < 200 {
			seen[s] = true
			diags = append(diags, s)
		}
	}
	defer func() {
		if r.diag != "" && len(diags) > 0 {
			_ = writeAtomic(filepath.Join(r.diag, filepath.FromSlash(p)+".diag"), []byte(strings.Join(diags, "\n")+"\n"))
		}
	}()
	// Each part is drawn on its own, so a failure in one keeps the other.
	part := func(f func() error) {
		defer func() {
			if v := recover(); v != nil && firstErr == nil {
				firstErr = fmt.Errorf("panic: %v at %s", v, panicSite(debug.Stack()))
			}
		}()
		if err := f(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	// A document that is not itself a print test is also judged on screen,
	// even when print tests use it as a reference.
	if !isPrintTest(p) {
		part(func() error {
			img, err := render.HTMLContext(ctx, html, "", opts)
			if err != nil {
				return err
			}
			files[".png"], err = encodePNG(img)
			return err
		})
	}
	if print {
		part(func() error {
			o := opts
			o.Fonts = onerender.NewRegisteredFonts()
			o.Fonts.SetSystemFonts(sysFonts{r})
			po := onerender.PagedOptions{Width: pageW, Height: pageH,
				Margin: [4]float64{pageMargin, pageMargin, pageMargin, pageMargin}, MaxPages: maxPages}
			pages, err := render.PagesContext(ctx, html, "", o, po)
			if err != nil {
				return err
			}
			for i, img := range pages {
				if files[fmt.Sprintf(".p%d.png", i+1)], err = encodePNG(img); err != nil {
					return err
				}
			}
			return nil
		})
	}
	return files, firstErr
}

type parsedURL struct{ path, query string }

// parseURL reduces an absolute address to a path and query on the suite's
// server; every host is served from the same checkout.
func parseURL(u string) (parsedURL, error) {
	rest := u
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
		if j := strings.IndexByte(rest, '/'); j >= 0 {
			rest = rest[j:]
		} else {
			rest = "/"
		}
	}
	if i := strings.IndexByte(rest, '#'); i >= 0 {
		rest = rest[:i]
	}
	pth, q, _ := strings.Cut(rest, "?")
	if !strings.HasPrefix(pth, "/") {
		return parsedURL{}, fmt.Errorf("not a path: %q", u)
	}
	return parsedURL{pth, q}, nil
}

// Print documents.

var (
	printFlags = map[string]bool{"tentative": true, "https": true, "http": true, "sub": true, "www": true, "h2": true}
	linkRe     = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	attrRe     = regexp.MustCompile(`(?is)\b(rel|href)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>"']+))`)
)

// isPrintTest applies WPT's file-name rules for print reftests: a name that
// ends in -print before its extension and any flag segments such as
// .tentative, or any file under a directory named print.
func isPrintTest(p string) bool {
	dir, base := path.Split(p)
	for _, d := range strings.Split(strings.Trim(dir, "/"), "/") {
		if d == "print" {
			return true
		}
	}
	parts := strings.Split(base, ".")
	if len(parts) < 2 {
		return false
	}
	parts = parts[:len(parts)-1]
	for len(parts) > 1 && printFlags[parts[len(parts)-1]] {
		parts = parts[:len(parts)-1]
	}
	return strings.HasSuffix(parts[len(parts)-1], "-print")
}

// printDocuments returns the listed documents that are paginated: print
// tests and every reference they reach through link rel=match or mismatch,
// because the judge compares a print test and its references page by page.
func printDocuments(wpt string, paths []string) map[string]bool {
	set := map[string]bool{}
	var queue []string
	for _, p := range paths {
		if isPrintTest(p) {
			set[p] = true
			queue = append(queue, p)
		}
	}
	for len(queue) > 0 && len(set) < 1<<20 {
		p := queue[0]
		queue = queue[1:]
		b, err := os.ReadFile(filepath.Join(wpt, filepath.FromSlash(p)))
		if err != nil {
			continue
		}
		for _, l := range linkRe.FindAll(b, -1) {
			var rel, href string
			for _, m := range attrRe.FindAllSubmatch(l, -1) {
				v := string(m[2]) + string(m[3]) + string(m[4])
				switch asciiFold(string(m[1])) {
				case "rel":
					rel = asciiFold(v)
				case "href":
					href = strings.TrimSpace(v)
				}
			}
			if href == "" || !(rel == "match" || rel == "mismatch" || rel == "reference") {
				continue
			}
			ref := href
			if strings.HasPrefix(href, "/") {
				ref = path.Clean(href[1:])
			} else if !strings.Contains(href, ":") {
				ref = path.Join(path.Dir(p), href)
			} else {
				continue
			}
			if i := strings.IndexAny(ref, "?#"); i >= 0 {
				ref = ref[:i]
			}
			if !set[ref] {
				set[ref] = true
				queue = append(queue, ref)
			}
		}
	}
	return set
}

// panicSite names where a panic came from: up to ten frames of the stack
// outside the runtime and the recover that caught it, innermost first.
func panicSite(stack []byte) string {
	lines := strings.Split(string(stack), "\n")
	var frames []string
	for i := 1; i+1 < len(lines) && len(frames) < 10; i += 2 {
		fn := lines[i]
		if strings.HasPrefix(fn, "runtime.") || strings.HasPrefix(fn, "panic(") || strings.Contains(fn, "debug.Stack") || strings.Contains(fn, "main.(*renderer).draw.") {
			continue
		}
		loc := strings.TrimSpace(lines[i+1])
		if j := strings.LastIndex(loc, " +0x"); j > 0 {
			loc = loc[:j]
		}
		if k := strings.LastIndex(fn, "("); k > 0 {
			fn = fn[:k]
		}
		frames = append(frames, fn+" "+loc)
	}
	if len(frames) == 0 {
		return "unknown"
	}
	return strings.Join(frames, " <- ")
}

var (
	linkTagRe = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	attrAnyRe = regexp.MustCompile(`(?is)\b([a-z-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>"']+))`)
)

// linkCharsetMap finds the style sheets the document links with a charset
// attribute, by the path they are served at. The attribute gives the
// encoding of the sheet when nothing in the sheet or its headers does (CSS
// Syntax 3.2, the environment encoding).
func linkCharsetMap(html, dir string) map[string]encoding.Encoding {
	var out map[string]encoding.Encoding
	for _, l := range linkTagRe.FindAllString(html, -1) {
		var rel, href, cs string
		for _, a := range attrAnyRe.FindAllStringSubmatch(l, -1) {
			v := a[2] + a[3] + a[4]
			switch asciiFold(a[1]) {
			case "rel":
				rel = asciiFold(v)
			case "href":
				href = strings.TrimSpace(v)
			case "charset":
				cs = v
			}
		}
		e, ok := encoding.Lookup(cs)
		if !ok || href == "" || !strings.Contains(" "+rel+" ", " stylesheet ") {
			continue
		}
		if i := strings.IndexAny(href, "?#"); i >= 0 {
			href = href[:i]
		}
		if strings.Contains(href, "://") {
			continue
		}
		p := href
		if !strings.HasPrefix(p, "/") {
			p = path.Join(dir, p)
		}
		if out == nil {
			out = map[string]encoding.Encoding{}
		}
		out[p] = e
	}
	return out
}

// linkedSheets finds the paths of the style sheets the document links with
// <link rel=stylesheet>.
func linkedSheets(html, dir string) map[string]bool {
	var out map[string]bool
	for _, l := range linkTagRe.FindAllString(html, -1) {
		var rel, href string
		for _, a := range attrAnyRe.FindAllStringSubmatch(l, -1) {
			v := a[2] + a[3] + a[4]
			switch asciiFold(a[1]) {
			case "rel":
				rel = asciiFold(v)
			case "href":
				href = strings.TrimSpace(v)
			}
		}
		if href == "" || !strings.Contains(" "+rel+" ", " stylesheet ") || strings.Contains(href, "://") {
			continue
		}
		if i := strings.IndexAny(href, "?#"); i >= 0 {
			href = href[:i]
		}
		p := href
		if !strings.HasPrefix(p, "/") {
			p = path.Join(dir, p)
		}
		if out == nil {
			out = map[string]bool{}
		}
		out[p] = true
	}
	return out
}

// document answers the library's request for the source of a nested document:
// a served file that is HTML or XHTML. Images, SVG and everything else stay
// resources.
func (r *renderer) document(u string) (string, bool) {
	pu, err := parseURL(u)
	if err != nil {
		return "", false
	}
	b, h, ok := r.env.serve(pu.path, pu.query)
	if !ok {
		return "", false
	}
	ext := asciiFold(path.Ext(pu.path))
	xml := ext == ".xht" || ext == ".xhtml" || strings.Contains(h["content-type"], "xhtml")
	html := ext == ".html" || ext == ".htm" || ext == ".shtml" || strings.HasPrefix(h["content-type"], "text/html")
	if !xml && !html {
		return "", false
	}
	text, _ := decodeDocument(b, h, xml)
	return text, true
}
