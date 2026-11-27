// Package xmlfmt implements XML on top of a memory-mapped byte slice.
// Element extents are found with a tag-depth scanner that jumps between '<'
// characters with bytes.IndexByte, so huge files are traversed quickly without
// building a DOM.
package xmlfmt

import (
	"bytes"
	"html"
	"io"
	"strings"

	"treehemoth/internal/apperr"
	"treehemoth/internal/format"
)

func init() { format.Register(Format{}) }

// Format is the XML format descriptor.
type Format struct{}

func (Format) ID() string          { return "xml" }
func (Format) DisplayName() string { return "XML" }
func (Format) Extensions() []string {
	return []string{".xml", ".xsd", ".xsl", ".xslt", ".svg", ".rss", ".atom", ".kml", ".gpx", ".plist", ".xaml", ".csproj", ".config", ".jpk"}
}
func (Format) QueryLanguage() string { return "xpath" }
func (Format) Sniff(head []byte) bool {
	b := format.TrimBOMAndSpace(head)
	return len(b) > 1 && b[0] == '<' && (b[1] == '?' || b[1] == '!' || isNameStart(b[1]))
}
func (Format) Open(data []byte) (format.Document, error) { return &Doc{d: data}, nil }

// Doc is an opened XML document.
type Doc struct{ d []byte }

const maxPretty = 16 << 20

func isNameStart(c byte) bool {
	return c == '_' || c == ':' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}

func xerr(code string, off int) error { return apperr.New("xml."+code, "offset", off) }

func (x *Doc) Size() int64         { return int64(len(x.d)) }
func (x *Doc) Root() format.Span   { return format.Span{Start: format.RootStart, End: int64(len(x.d))} }
func (x *Doc) UsesNameIndex() bool { return true }

// scanTag scans a start tag beginning at i ('<'). Returns position after '>'.
func scanTag(d []byte, i, lim int) (int, bool, error) {
	j := i + 1
	for j < lim {
		c := d[j]
		switch c {
		case '"', '\'':
			k := bytes.IndexByte(d[j+1:lim], c)
			if k < 0 {
				return 0, false, xerr("unterminatedAttr", j)
			}
			j += k + 2
			continue
		case '>':
			return j + 1, d[j-1] == '/', nil
		}
		j++
	}
	return 0, false, xerr("unterminatedTag", i)
}

// skipSpecial skips <!-- -->, <![CDATA[ ]]>, <? ?>, <!DOCTYPE ...> at i.
func skipSpecial(d []byte, i, lim int) (int, error) {
	r := d[i:lim]
	find := func(open int, close string) (int, error) {
		k := bytes.Index(r[open:], []byte(close))
		if k < 0 {
			return 0, xerr("unterminatedMarkup", i)
		}
		return i + open + k + len(close), nil
	}
	switch {
	case bytes.HasPrefix(r, []byte("<!--")):
		return find(4, "-->")
	case bytes.HasPrefix(r, []byte("<![CDATA[")):
		return find(9, "]]>")
	case bytes.HasPrefix(r, []byte("<?")):
		return find(2, "?>")
	}
	// <!DOCTYPE ...> possibly with internal subset [ ... ]
	inSubset := false
	for j := i + 2; j < lim; j++ {
		switch d[j] {
		case '[':
			inSubset = true
		case ']':
			inSubset = false
		case '"', '\'':
			k := bytes.IndexByte(d[j+1:lim], d[j])
			if k < 0 {
				return 0, xerr("unterminatedMarkup", i)
			}
			j += k + 1
		case '>':
			if !inSubset {
				return j + 1, nil
			}
		}
	}
	return 0, xerr("unterminatedMarkup", i)
}

func skipElement(d []byte, i, lim int) (int, error) {
	te, self, err := scanTag(d, i, lim)
	if err != nil || self {
		return te, err
	}
	depth := 1
	p := te
	for {
		k := bytes.IndexByte(d[p:lim], '<')
		if k < 0 || p+k+1 >= lim {
			return 0, apperr.New("xml.unterminatedElement", "offset", i, "name", tagName(d, i))
		}
		q := p + k
		switch d[q+1] {
		case '/':
			g := bytes.IndexByte(d[q:lim], '>')
			if g < 0 {
				return 0, xerr("unterminatedTag", q)
			}
			p = q + g + 1
			depth--
			if depth == 0 {
				return p, nil
			}
		case '!', '?':
			e, err := skipSpecial(d, q, lim)
			if err != nil {
				return 0, err
			}
			p = e
		default:
			e, s, err := scanTag(d, q, lim)
			if err != nil {
				return 0, err
			}
			p = e
			if !s {
				depth++
			}
		}
	}
}

func tagName(d []byte, i int) string {
	j := i + 1
	for j < len(d) {
		c := d[j]
		if format.IsSpace(c) || c == '/' || c == '>' {
			break
		}
		j++
	}
	return string(d[i+1 : j])
}

// closeStart returns the position of the element's closing tag "</".
func (x *Doc) closeStart(s format.Span) int {
	k := bytes.LastIndex(x.d[s.Start:s.End], []byte("</"))
	if k < 0 {
		return int(s.End)
	}
	return int(s.Start) + k
}

func (x *Doc) ChildrenStart(parent format.Span) (int64, error) {
	if parent.IsRoot() {
		return 0, nil
	}
	te, self, err := scanTag(x.d, int(parent.Start), int(parent.End))
	if err != nil {
		return 0, err
	}
	if self {
		return parent.End, nil
	}
	return int64(te), nil
}

func (x *Doc) NextChild(parent format.Span, pos int64) (format.Span, int64, bool, error) {
	d := x.d
	lim := len(d)
	if !parent.IsRoot() {
		if pos >= parent.End {
			return format.Span{}, 0, false, nil
		}
		lim = x.closeStart(parent)
	}
	i := int(pos)
	for i < lim {
		k := bytes.IndexByte(d[i:lim], '<')
		if k < 0 {
			return format.Span{}, 0, false, nil
		}
		i += k
		if i+1 >= lim {
			return format.Span{}, 0, false, nil
		}
		switch d[i+1] {
		case '!', '?':
			e, err := skipSpecial(d, i, lim)
			if err != nil {
				return format.Span{}, 0, false, err
			}
			i = e
			continue
		case '/':
			return format.Span{}, 0, false, nil
		}
		var end int
		var err error
		if parent.IsRoot() {
			end, err = x.rootElementEnd(i, lim)
		} else {
			end, err = skipElement(d, i, lim)
		}
		if err != nil {
			return format.Span{}, 0, false, err
		}
		return format.Span{Start: int64(i), End: int64(end)}, int64(end), true, nil
	}
	return format.Span{}, 0, false, nil
}

// quickScan bounds the scan of the root element; beyond it the root element is
// assumed to end at the last closing tag of the file, so opening is instant.
const quickScan = 64 << 20

func (x *Doc) rootElementEnd(i, lim int) (int, error) {
	d := x.d
	if lim-i <= quickScan {
		return skipElement(d, i, lim)
	}
	if end, err := skipElement(d, i, i+quickScan); err == nil {
		return end, nil
	}
	k := bytes.LastIndex(d[i:lim], []byte("</"))
	if k > 0 {
		if g := bytes.IndexByte(d[i+k:lim], '>'); g > 0 {
			return i + k + g + 1, nil
		}
	}
	return skipElement(d, i, lim)
}

func (x *Doc) Name(s format.Span) string {
	if s.IsRoot() {
		return ""
	}
	return tagName(x.d, int(s.Start))
}

// parseAttrs parses attributes of the start tag at i. max<=0 means unlimited.
func parseAttrs(d []byte, i, tagEnd, max int) ([]format.Attr, bool) {
	var out []format.Attr
	j := i + 1
	for j < tagEnd && !format.IsSpace(d[j]) && d[j] != '/' && d[j] != '>' {
		j++
	}
	for j < tagEnd {
		for j < tagEnd && format.IsSpace(d[j]) {
			j++
		}
		if j >= tagEnd || d[j] == '/' || d[j] == '>' {
			break
		}
		ns := j
		for j < tagEnd && d[j] != '=' && !format.IsSpace(d[j]) && d[j] != '>' && d[j] != '/' {
			j++
		}
		name := string(d[ns:j])
		for j < tagEnd && format.IsSpace(d[j]) {
			j++
		}
		val := ""
		if j < tagEnd && d[j] == '=' {
			j++
			for j < tagEnd && format.IsSpace(d[j]) {
				j++
			}
			if j < tagEnd && (d[j] == '"' || d[j] == '\'') {
				q := d[j]
				k := bytes.IndexByte(d[j+1:tagEnd], q)
				if k < 0 {
					break
				}
				val = html.UnescapeString(string(d[j+1 : j+1+k]))
				j += k + 2
			}
		}
		if max > 0 && len(out) >= max {
			return out, true
		}
		out = append(out, format.Attr{Name: name, Value: val})
	}
	return out, false
}

// innerFirstElement returns position of first child element in [from, to) or -1.
func innerFirstElement(d []byte, from, to int) int {
	i := from
	for i < to {
		k := bytes.IndexByte(d[i:to], '<')
		if k < 0 {
			return -1
		}
		q := i + k
		if q+1 >= to {
			return -1
		}
		if d[q+1] == '!' || d[q+1] == '?' {
			e, err := skipSpecial(d, q, to)
			if err != nil {
				return -1
			}
			i = e
			continue
		}
		if d[q+1] == '/' {
			return -1
		}
		return q
	}
	return -1
}

// textContent extracts text from raw element content (comments skipped,
// CDATA kept, entities decoded).
func textContent(raw []byte) string {
	var b strings.Builder
	i := 0
	for i < len(raw) {
		k := bytes.IndexByte(raw[i:], '<')
		if k < 0 {
			b.WriteString(html.UnescapeString(string(raw[i:])))
			break
		}
		b.WriteString(html.UnescapeString(string(raw[i : i+k])))
		i += k
		switch {
		case bytes.HasPrefix(raw[i:], []byte("<![CDATA[")):
			e := bytes.Index(raw[i+9:], []byte("]]>"))
			if e < 0 {
				b.Write(raw[i+9:])
				return b.String()
			}
			b.Write(raw[i+9 : i+9+e])
			i += 9 + e + 3
		default:
			e := bytes.IndexByte(raw[i:], '>')
			if e < 0 {
				return b.String()
			}
			i += e + 1
		}
	}
	return b.String()
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func (x *Doc) Info(s format.Span, index int64) format.NodeInfo {
	if s.IsRoot() {
		return format.NodeInfo{Start: s.Start, End: s.End, Kind: format.KindDocument, Index: -1, HasChildren: len(x.d) > 0}
	}
	d := x.d
	n := format.NodeInfo{Start: s.Start, End: s.End, Index: index, Kind: format.KindElement}
	n.Name = tagName(d, int(s.Start))
	te, self, err := scanTag(d, int(s.Start), int(s.End))
	if err != nil {
		return n
	}
	n.Attrs, n.AttrsTruncated = parseAttrs(d, int(s.Start), te, 32)
	if self {
		n.Scalar = true
		return n
	}
	cs := x.closeStart(s)
	if innerFirstElement(d, te, cs) >= 0 {
		n.HasChildren = true
		return n
	}
	n.Scalar = true
	raw := d[te:cs]
	if len(raw) > 2048 {
		raw = raw[:2048]
	}
	n.Preview = format.Truncate(collapse(textContent(raw)), 200)
	return n
}

func (x *Doc) Value(s format.Span) (string, bool) {
	if s.IsRoot() {
		return "", false
	}
	te, self, err := scanTag(x.d, int(s.Start), int(s.End))
	if err != nil {
		return "", false
	}
	if self {
		return "", true
	}
	cs := x.closeStart(s)
	if innerFirstElement(x.d, te, cs) >= 0 {
		return "", false
	}
	raw := x.d[te:cs]
	if len(raw) > 4<<20 {
		raw = raw[:4<<20]
	}
	return strings.TrimSpace(textContent(raw)), true
}

func (x *Doc) AllAttrs(s format.Span) []format.Attr {
	if s.IsRoot() {
		return nil
	}
	te, _, err := scanTag(x.d, int(s.Start), int(s.End))
	if err != nil {
		return nil
	}
	a, _ := parseAttrs(x.d, int(s.Start), te, 0)
	return a
}

func localName(n string) string {
	if i := strings.IndexByte(n, ':'); i >= 0 {
		return n[i+1:]
	}
	return n
}

func (x *Doc) Attr(s format.Span, name string) (string, bool) {
	for _, a := range x.AllAttrs(s) {
		if a.Name == name || (!strings.Contains(name, ":") && localName(a.Name) == name) {
			return a.Value, true
		}
	}
	return "", false
}

func (x *Doc) Bytes(s format.Span) []byte {
	if s.IsRoot() {
		return x.d
	}
	return x.d[s.Start:s.End]
}

type tokKind int

const (
	tStart tokKind = iota
	tEnd
	tSelf
	tText
	tOther
)

type tok struct {
	k tokKind
	s string
}

func tokenize(r []byte) ([]tok, error) {
	var out []tok
	i := 0
	for i < len(r) {
		k := bytes.IndexByte(r[i:], '<')
		if k < 0 {
			if t := strings.TrimSpace(string(r[i:])); t != "" {
				out = append(out, tok{tText, t})
			}
			break
		}
		if k > 0 {
			if t := strings.TrimSpace(string(r[i : i+k])); t != "" {
				out = append(out, tok{tText, t})
			}
		}
		i += k
		if i+1 >= len(r) {
			break
		}
		switch r[i+1] {
		case '!', '?':
			e, err := skipSpecial(r, i, len(r))
			if err != nil {
				return nil, err
			}
			kind := tOther
			if bytes.HasPrefix(r[i:], []byte("<![CDATA[")) {
				kind = tText
			}
			out = append(out, tok{kind, string(r[i:e])})
			i = e
		case '/':
			g := bytes.IndexByte(r[i:], '>')
			if g < 0 {
				return nil, xerr("unterminatedTag", i)
			}
			out = append(out, tok{tEnd, string(r[i : i+g+1])})
			i += g + 1
		default:
			e, self, err := scanTag(r, i, len(r))
			if err != nil {
				return nil, err
			}
			kind := tStart
			if self {
				kind = tSelf
			}
			out = append(out, tok{kind, string(r[i:e])})
			i = e
		}
	}
	return out, nil
}

func (x *Doc) Pretty(s format.Span) (string, error) {
	raw := x.Bytes(s)
	if len(raw) > maxPretty {
		return "", apperr.New("pretty.tooLarge", "limit", maxPretty)
	}
	return Indent(raw, "  ")
}

// Indent re-formats raw XML with one element per line, using unit per level.
// Elements containing only text are kept on one line.
func Indent(raw []byte, unit string) (string, error) {
	toks, err := tokenize(raw)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.Grow(len(raw) + len(raw)/4)
	depth := 0
	line := func(t string) {
		if depth < 0 {
			depth = 0
		}
		b.WriteString(strings.Repeat(unit, depth))
		b.WriteString(t)
		b.WriteByte('\n')
	}
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch t.k {
		case tStart:
			if i+2 < len(toks) && toks[i+1].k == tText && toks[i+2].k == tEnd {
				line(t.s + toks[i+1].s + toks[i+2].s)
				i += 2
			} else if i+1 < len(toks) && toks[i+1].k == tEnd {
				line(t.s + toks[i+1].s)
				i++
			} else {
				line(t.s)
				depth++
			}
		case tEnd:
			depth--
			line(t.s)
		default:
			line(t.s)
		}
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// minText drops whitespace-only text and trims leading/trailing whitespace
// runs that contain a line break (indentation), keeping ordinary spaces.
func minText(t []byte) []byte {
	if len(bytes.TrimSpace(t)) == 0 {
		return nil
	}
	lead := len(t) - len(bytes.TrimLeft(t, " \t\r\n"))
	if bytes.ContainsAny(t[:lead], "\n") {
		t = t[lead:]
	}
	trail := len(t) - len(bytes.TrimRight(t, " \t\r\n"))
	if bytes.ContainsAny(t[len(t)-trail:], "\n") {
		t = t[:len(t)-trail]
	}
	return t
}

// Minify removes whitespace-only text between markup and indentation around
// text. Attributes, comments and CDATA are preserved byte for byte.
func Minify(r []byte) (string, error) {
	var b strings.Builder
	b.Grow(len(r))
	i := 0
	for i < len(r) {
		k := bytes.IndexByte(r[i:], '<')
		if k < 0 {
			b.Write(minText(r[i:]))
			break
		}
		if k > 0 {
			b.Write(minText(r[i : i+k]))
		}
		i += k
		if i+1 >= len(r) {
			b.Write(r[i:])
			break
		}
		var e int
		var err error
		switch r[i+1] {
		case '!', '?':
			e, err = skipSpecial(r, i, len(r))
		case '/':
			g := bytes.IndexByte(r[i:], '>')
			if g < 0 {
				return "", xerr("unterminatedTag", i)
			}
			e = i + g + 1
		default:
			e, _, err = scanTag(r, i, len(r))
		}
		if err != nil {
			return "", err
		}
		b.Write(r[i:e])
		i = e
	}
	return b.String(), nil
}

func (x *Doc) WriteCollection(w io.Writer, nodes []format.Span) error {
	if _, err := io.WriteString(w, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<results>\n"); err != nil {
		return err
	}
	for _, n := range nodes {
		if _, err := io.WriteString(w, "  "); err != nil {
			return err
		}
		if _, err := w.Write(x.Bytes(n)); err != nil {
			return err
		}
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, "</results>\n")
	return err
}
