# wptrender

Draws web-platform-tests reftest files with onerender and writes PNG files, so
that a judge which compares images can score onerender beside other renderers.
It is its own Go module and uses only the public onerender API (`render`, the
root package and the font packages).

```
cd tools/wptrender
go run . -wpt <checkout> -list files.txt -out <dir> [-j 8] [-timeout 60s] [-budget 25m]
```

`files.txt` holds one WPT-relative path per line (tests and references). For
each path the tool writes, under `-out`:

- `<path>.png`: the document drawn in an 800 by 600 CSS px window at device
  scale 1, on an opaque white canvas, with classic scrollbars;
- for a print reftest, `<path>.p1.png`, `<path>.p2.png`, and so on instead, one
  per page, and no single image. A print reftest is a file whose name ends in
  `-print` before its extension and flags (`x-print.html`,
  `x-print.tentative.html`) or that lies under a directory named `print`; the
  references those files link with `rel=match` or `rel=mismatch` are paginated
  too. Pages are 480 by 288 px with 48 px margins unless the document's own
  `@page` rules say otherwise;
- `<path>.err` holding the reason when the document could not be drawn.

A path that already has a `.png`, `.p1.png` or `.err` is skipped, so a run can
be repeated, or cut short with `-budget`, until the whole list is done.
`-force` draws again. Each document has `-timeout` to finish.

## The environment

- Time 0; animations in their initial state.
- Fonts: the library's default fonts (Liberation, Carlito, Caladea, the symbol
  fallback) and the CJK fonts module, with no script packages and no emoji.
  `fonts/Ahem.ttf` of the checkout is installed as the system font `Ahem`, and
  is never a fallback. The fonts under `fonts/CSSTest` and `fonts/ahem-extra`
  are installed too (`-extra-fonts=false` turns that off), each family under
  the names in its name table.
- The document is served from `https://document.invalid/<path>` onto the
  checkout; every other host name reaches the same files. Files named
  `*.sub.*` have `{{host}}`, `{{hosts[..][..]}}`, `{{domains[..]}}`,
  `{{ports[..][..]}}` (all 8000), `{{location[..]}}` and `{{uuid()}}`
  replaced. `?pipe=header(name,value)` and a `<file>.headers` file set response
  headers: a `Content-Type` charset decides how a document or a style sheet is
  decoded, and `Content-Language` becomes the equivalent `<meta>` pragma.
- `.xht` and `.xhtml` files are read as XML in the sense that CDATA sections,
  empty-element tags and processing instructions are rewritten before the HTML
  parser sees them. This is not an XML parser.

## Licence of the fonts it reads

The tool contains no fonts. It reads `fonts/Ahem.ttf` and
the CSSTest and ahem-extra fonts from the WPT checkout it is given. Those are distributed with
web-platform-tests under their own notices (`fonts/CSSTest/LICENSE`; the
checkout's `LICENSE.md` is the BSD 3-Clause licence). The default and CJK fonts
come from the onerender font packages under the SIL Open Font License.
