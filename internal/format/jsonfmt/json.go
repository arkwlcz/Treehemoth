// Package jsonfmt implements the JSON (and JSON Lines) format on top of a
// memory-mapped byte slice. It never decodes the whole file: children are found
// by a fast structural scan that only tracks bracket depth and strings.
package jsonfmt

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"treehemoth/internal/apperr"
	"treehemoth/internal/format"
)

func init() { format.Register(Format{}) }

// Format is the JSON format descriptor.
type Format struct{}

func (Format) ID() string          { return "json" }
func (Format) DisplayName() string { return "JSON" }
func (Format) Extensions() []string {
	return []string{".json", ".jsonl", ".ndjson", ".geojson", ".har", ".webmanifest", ".map"}
}
func (Format) QueryLanguage() string { return "jsonpath" }
func (Format) Sniff(head []byte) bool {
	b := format.TrimBOMAndSpace(head)
	return len(b) > 0 && (b[0] == '{' || b[0] == '[')
}
func (Format) Open(data []byte) (format.Document, error) { return &Doc{d: data}, nil }

// Doc is an opened JSON document.
type Doc struct{ d []byte }

const maxPretty = 16 << 20

var bom = []byte{0xEF, 0xBB, 0xBF}

func (x *Doc) Size() int64         { return int64(len(x.d)) }
func (x *Doc) Root() format.Span   { return format.Span{Start: format.RootStart, End: int64(len(x.d))} }
func (x *Doc) UsesNameIndex() bool { return false }

func (x *Doc) ws(i, lim int) int {
	for i < lim && format.IsSpace(x.d[i]) {
		i++
	}
	return i
}

func synErr(code string, off int) error { return apperr.New("json."+code, "offset", off) }

func skipString(d []byte, i, lim int) (int, error) {
	start := i
	i++
	for i < lim {
		k := bytes.IndexByte(d[i:lim], '"')
		if k < 0 {
			break
		}
		j := i + k
		b := 0
		for p := j - 1; p > start && d[p] == '\\'; p-- {
			b++
		}
		if b%2 == 0 {
			return j + 1, nil
		}
		i = j + 1
	}
	return 0, synErr("unterminatedString", start)
}

func isDelim(c byte) bool {
	return format.IsSpace(c) || c == ',' || c == ']' || c == '}' || c == ':'
}

var structural = func() (t [256]bool) {
	for _, c := range []byte(`"{}[]`) {
		t[c] = true
	}
	return
}()

func skipContainer(d []byte, i, lim int) (int, error) {
	start := i
	depth := 0
	for i < lim {
		// fast path: skip bytes that cannot change structure
		for i < lim && !structural[d[i]] {
			i++
		}
		if i >= lim {
			break
		}
		switch d[i] {
		case '"':
			// inline string skip: faster than IndexByte for short strings
			i++
			for i < lim {
				c := d[i]
				if c == '\\' {
					i += 2
					continue
				}
				if c == '"' {
					break
				}
				i++
			}
			if i >= lim {
				return 0, synErr("unterminatedString", start)
			}
			i++
			continue
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				return i + 1, nil
			}
		}
		i++
	}
	return 0, synErr("unterminatedContainer", start)
}

func skipValue(d []byte, i, lim int) (int, error) {
	if i >= lim {
		return 0, synErr("unexpectedEnd", i)
	}
	c := d[i]
	switch {
	case c == '{' || c == '[':
		return skipContainer(d, i, lim)
	case c == '"':
		return skipString(d, i, lim)
	case c == '-' || (c >= '0' && c <= '9') || c == 't' || c == 'f' || c == 'n':
		j := i
		for j < lim && !isDelim(d[j]) {
			j++
		}
		return j, nil
	}
	return 0, synErr("unexpectedChar", i)
}

// quickScan is how far a top-level value is scanned before assuming it
// extends to the last closing bracket of the file. This keeps opening huge
// single-document files instant while JSON Lines files still work.
const quickScan = 64 << 20

func (x *Doc) topValueEnd(i, lim int) (int, error) {
	d := x.d
	if lim-i <= quickScan || (d[i] != '{' && d[i] != '[') {
		return skipValue(d, i, lim)
	}
	if end, err := skipValue(d, i, i+quickScan); err == nil {
		return end, nil
	}
	j := lim - 1
	for j > i && format.IsSpace(d[j]) {
		j--
	}
	if (d[i] == '{' && d[j] == '}') || (d[i] == '[' && d[j] == ']') {
		return j + 1, nil
	}
	return skipValue(d, i, lim)
}

// split separates an object member span into key and value spans.
func (x *Doc) split(s format.Span) (key, val format.Span, hasKey bool) {
	if s.IsRoot() {
		return format.Span{}, s, false
	}
	st, en := int(s.Start), int(s.End)
	if st < en && x.d[st] == '"' {
		ke, err := skipString(x.d, st, en)
		if err == nil && ke < en {
			j := x.ws(ke, en)
			if j < en && x.d[j] == ':' {
				v := x.ws(j+1, en)
				return format.Span{Start: s.Start, End: int64(ke)}, format.Span{Start: int64(v), End: s.End}, true
			}
		}
	}
	return format.Span{}, s, false
}

// ValueSpan returns the value part of a node (strips "key": for members).
func (x *Doc) ValueSpan(s format.Span) format.Span { _, v, _ := x.split(s); return v }

func (x *Doc) isContainer(v format.Span) bool {
	return v.Start >= 0 && v.Start < v.End && (x.d[v.Start] == '{' || x.d[v.Start] == '[')
}

func (x *Doc) ChildrenStart(parent format.Span) (int64, error) {
	if parent.IsRoot() {
		if bytes.HasPrefix(x.d, bom) {
			return 3, nil
		}
		return 0, nil
	}
	v := x.ValueSpan(parent)
	if !x.isContainer(v) {
		return parent.End, nil
	}
	return v.Start + 1, nil
}

func (x *Doc) NextChild(parent format.Span, pos int64) (format.Span, int64, bool, error) {
	d := x.d
	if parent.IsRoot() {
		lim := len(d)
		i := x.ws(int(pos), lim)
		if i >= lim {
			return format.Span{}, 0, false, nil
		}
		end, err := x.topValueEnd(i, lim)
		if err != nil {
			return format.Span{}, 0, false, err
		}
		return format.Span{Start: int64(i), End: int64(end)}, int64(end), true, nil
	}
	v := x.ValueSpan(parent)
	if !x.isContainer(v) {
		return format.Span{}, 0, false, nil
	}
	open := d[v.Start]
	lim := int(v.End) - 1
	i := x.ws(int(pos), lim)
	if i < lim && d[i] == ',' {
		i = x.ws(i+1, lim)
	}
	if i >= lim {
		return format.Span{}, 0, false, nil
	}
	if open == '{' {
		if d[i] != '"' {
			return format.Span{}, 0, false, synErr("expectedKey", i)
		}
		ke, err := skipString(d, i, lim)
		if err != nil {
			return format.Span{}, 0, false, err
		}
		j := x.ws(ke, lim)
		if j >= lim || d[j] != ':' {
			return format.Span{}, 0, false, synErr("expectedColon", j)
		}
		j = x.ws(j+1, lim)
		ve, err := skipValue(d, j, lim)
		if err != nil {
			return format.Span{}, 0, false, err
		}
		return format.Span{Start: int64(i), End: int64(ve)}, int64(ve), true, nil
	}
	ve, err := skipValue(d, i, lim)
	if err != nil {
		return format.Span{}, 0, false, err
	}
	return format.Span{Start: int64(i), End: int64(ve)}, int64(ve), true, nil
}

// decodeString decodes a raw JSON string literal (with quotes).
func decodeString(raw []byte, max int) string {
	if max > 0 && len(raw) > max {
		inner := raw[1:max]
		// avoid cutting an escape sequence in half
		if k := bytes.LastIndexByte(inner, '\\'); k >= 0 && len(inner)-k < 7 {
			inner = inner[:k]
		}
		var s string
		if json.Unmarshal(append(append([]byte{'"'}, inner...), '"'), &s) == nil {
			return s + "…"
		}
		return string(inner) + "…"
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	if len(raw) >= 2 {
		return string(raw[1 : len(raw)-1])
	}
	return string(raw)
}

func (x *Doc) Name(s format.Span) string {
	k, _, ok := x.split(s)
	if !ok {
		return ""
	}
	return decodeString(x.d[k.Start:k.End], 4096)
}

func (x *Doc) kindOf(v format.Span) format.Kind {
	if v.Start >= v.End {
		return format.KindNull
	}
	switch x.d[v.Start] {
	case '{':
		return format.KindObject
	case '[':
		return format.KindArray
	case '"':
		return format.KindString
	case 't', 'f':
		return format.KindBool
	case 'n':
		return format.KindNull
	}
	return format.KindNumber
}

func (x *Doc) Info(s format.Span, index int64) format.NodeInfo {
	if s.IsRoot() {
		return format.NodeInfo{Start: s.Start, End: s.End, Kind: format.KindDocument, Index: -1, HasChildren: len(format.TrimBOMAndSpace(x.d)) > 0}
	}
	n := format.NodeInfo{Start: s.Start, End: s.End, Index: index}
	n.Name = x.Name(s)
	v := x.ValueSpan(s)
	n.Kind = x.kindOf(v)
	switch n.Kind {
	case format.KindObject, format.KindArray:
		i := x.ws(int(v.Start)+1, int(v.End)-1)
		n.HasChildren = i < int(v.End)-1
	case format.KindString:
		n.Scalar = true
		n.Preview = format.Truncate(decodeString(x.d[v.Start:v.End], 2048), 200)
	default:
		n.Scalar = true
		n.Preview = format.Truncate(string(x.d[v.Start:v.End]), 200)
	}
	return n
}

func (x *Doc) Value(s format.Span) (string, bool) {
	if s.IsRoot() {
		return "", false
	}
	v := x.ValueSpan(s)
	switch x.kindOf(v) {
	case format.KindObject, format.KindArray:
		return "", false
	case format.KindString:
		return decodeString(x.d[v.Start:v.End], 4<<20), true
	}
	return string(x.d[v.Start:v.End]), true
}

func (x *Doc) Attr(format.Span, string) (string, bool) { return "", false }
func (x *Doc) AllAttrs(format.Span) []format.Attr      { return nil }

func (x *Doc) Bytes(s format.Span) []byte {
	if s.IsRoot() {
		return x.d
	}
	return x.d[s.Start:s.End]
}

func (x *Doc) Pretty(s format.Span) (string, error) {
	k, v, hasKey := x.split(s)
	if s.IsRoot() {
		v = format.Span{Start: 0, End: int64(len(x.d))}
	}
	if v.End-v.Start > maxPretty {
		return "", apperr.New("pretty.tooLarge", "limit", maxPretty)
	}
	raw := x.d[v.Start:v.End]
	var buf bytes.Buffer
	if hasKey {
		buf.Write(x.d[k.Start:k.End])
		buf.WriteString(": ")
	}
	if s.IsRoot() {
		// may be JSON Lines: indent each top-level value
		pos, _ := x.ChildrenStart(s)
		first := true
		for {
			c, next, ok, err := x.NextChild(s, pos)
			if err != nil {
				return "", err
			}
			if !ok {
				break
			}
			if !first {
				buf.WriteString("\n")
			}
			first = false
			if err := json.Indent(&buf, x.d[c.Start:c.End], "", "  "); err != nil {
				return "", apperr.New("json.invalid", "detail", err.Error())
			}
			pos = next
		}
		return buf.String(), nil
	}
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return "", apperr.New("json.invalid", "detail", err.Error())
	}
	return buf.String(), nil
}

func (x *Doc) WriteCollection(w io.Writer, nodes []format.Span) error {
	if _, err := io.WriteString(w, "[\n"); err != nil {
		return err
	}
	for i, n := range nodes {
		v := x.ValueSpan(n)
		if i > 0 {
			if _, err := io.WriteString(w, ",\n"); err != nil {
				return err
			}
		}
		if _, err := w.Write(x.d[v.Start:v.End]); err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, "\n]\n")
	return err
}

// Quote encodes s as a JSON string without HTML escaping.
func Quote(s string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimRight(b.String(), "\n")
}
