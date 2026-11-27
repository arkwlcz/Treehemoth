// Package format defines the interfaces every tree-structured file format
// implements. Adding a new format (YAML, TOML, ...) means implementing Format,
// Document and optionally Editor, then calling Register.
//
// Design: a Document never builds a full tree. Nodes are identified by their
// byte span inside the memory-mapped file. Children are discovered lazily by
// scanning the parent's byte range (NextChild), so opening a file costs
// nothing and expanding a node costs only a scan of that node's bytes.
package format

import (
	"io"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// RootStart marks the virtual document node that contains top-level values.
const RootStart int64 = -1

// Span is a half-open byte range [Start, End) of a node inside the file.
type Span struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

// IsRoot reports whether s is the virtual document node.
func (s Span) IsRoot() bool { return s.Start == RootStart }

// Kind is the type of a node.
type Kind string

const (
	KindDocument Kind = "document"
	KindObject   Kind = "object"
	KindArray    Kind = "array"
	KindString   Kind = "string"
	KindNumber   Kind = "number"
	KindBool     Kind = "bool"
	KindNull     Kind = "null"
	KindElement  Kind = "element"
)

// Attr is an attribute (XML) or similar named property shown in details.
type Attr struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// NodeInfo is a lightweight description of one node, cheap to compute.
type NodeInfo struct {
	Start          int64  `json:"start"`
	End            int64  `json:"end"`
	Kind           Kind   `json:"kind"`
	Name           string `json:"name"`
	Index          int64  `json:"index"`
	HasChildren    bool   `json:"hasChildren"`
	Scalar         bool   `json:"scalar"`
	Preview        string `json:"preview"`
	Attrs          []Attr `json:"attrs,omitempty"`
	AttrsTruncated bool   `json:"attrsTruncated,omitempty"`
}

// Span returns the node's span.
func (n NodeInfo) Span() Span { return Span{n.Start, n.End} }

// PathSegment is one step of a node's path from the document root.
type PathSegment struct {
	Name      string `json:"name"`
	Kind      Kind   `json:"kind"`
	Index     int64  `json:"index"`     // position among all siblings
	NameIndex int64  `json:"nameIndex"` // position among same-name siblings (-1 = unknown)
}

// Document is an opened, read-only view of a file.
type Document interface {
	Size() int64
	Root() Span
	// ChildrenStart returns the position where enumeration of parent's direct
	// children starts (to be passed to NextChild).
	ChildrenStart(parent Span) (int64, error)
	// NextChild parses the next direct child of parent at or after pos.
	// ok=false means there are no more children.
	NextChild(parent Span, pos int64) (child Span, next int64, ok bool, err error)
	// Name returns the node's key / tag name quickly ("" when unnamed).
	Name(s Span) string
	// Info describes the node. index is its position in the parent (or -1).
	Info(s Span, index int64) NodeInfo
	// Value returns the text value of a scalar / leaf node.
	Value(s Span) (string, bool)
	// Attr returns a named attribute (formats without attributes return false).
	Attr(s Span, name string) (string, bool)
	// AllAttrs returns all attributes of a node (may be nil).
	AllAttrs(s Span) []Attr
	// Bytes returns the raw bytes of the node.
	Bytes(s Span) []byte
	// Pretty returns a formatted rendering of the node (bounded size).
	Pretty(s Span) (string, error)
	// WriteCollection writes several nodes as one valid document of this format.
	WriteCollection(w io.Writer, nodes []Span) error
	// UsesNameIndex reports whether paths address siblings by name position
	// (XPath style) instead of plain index (JSONPath style).
	UsesNameIndex() bool
}

// Patch replaces bytes [Start, End) of the original file with Data.
// Start == End means insertion.
type Patch struct {
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Data  string `json:"data"`
}

// Caps says which edit operations are available for a node.
type Caps struct {
	SetValue       bool     `json:"setValue"`
	Rename         bool     `json:"rename"`
	Delete         bool     `json:"delete"`
	EditRaw        bool     `json:"editRaw"`
	AppendChild    bool     `json:"appendChild"`
	ChildNeedsName bool     `json:"childNeedsName"`
	ValueTypes     []string `json:"valueTypes,omitempty"`
}

// Editor is implemented by documents that support modification. Editing never
// touches the mapped file; it produces patches applied when saving.
type Editor interface {
	Capabilities(n NodeInfo) Caps
	SetValue(n NodeInfo, value, valueType string) ([]Patch, error)
	Rename(n NodeInfo, name string) ([]Patch, error)
	Delete(n NodeInfo, parent Span) ([]Patch, error)
	ReplaceRaw(n NodeInfo, raw string) ([]Patch, error)
	AppendChild(parent NodeInfo, name, raw string) ([]Patch, error)
}

// Format is a pluggable file format.
type Format interface {
	ID() string
	DisplayName() string
	Extensions() []string
	// Sniff inspects the beginning of a file.
	Sniff(head []byte) bool
	// QueryLanguage names the query parser ("xpath", "jsonpath", ...).
	QueryLanguage() string
	Open(data []byte) (Document, error)
}

var (
	regMu   sync.RWMutex
	formats []Format
)

// Register adds a format to the registry.
func Register(f Format) {
	regMu.Lock()
	defer regMu.Unlock()
	formats = append(formats, f)
}

// All returns all registered formats sorted by ID.
func All() []Format {
	regMu.RLock()
	defer regMu.RUnlock()
	out := append([]Format(nil), formats...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out
}

// ByID returns a registered format.
func ByID(id string) Format {
	for _, f := range All() {
		if f.ID() == id {
			return f
		}
	}
	return nil
}

// Detect chooses a format by content sniffing first, then by extension.
func Detect(path string, head []byte) Format {
	all := All()
	ext := strings.ToLower(filepath.Ext(path))
	for _, f := range all {
		for _, e := range f.Extensions() {
			if e == ext && f.Sniff(head) {
				return f
			}
		}
	}
	for _, f := range all {
		if f.Sniff(head) {
			return f
		}
	}
	for _, f := range all {
		for _, e := range f.Extensions() {
			if e == ext {
				return f
			}
		}
	}
	return nil
}

// TrimBOMAndSpace skips a UTF-8 BOM and leading whitespace.
func TrimBOMAndSpace(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		b = b[3:]
	}
	i := 0
	for i < len(b) && (b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r') {
		i++
	}
	return b[i:]
}

// IsSpace reports JSON/XML whitespace.
func IsSpace(c byte) bool { return c == ' ' || c == '\n' || c == '\r' || c == '\t' }

// LineIndent returns the leading whitespace of the line containing pos.
func LineIndent(d []byte, pos int) string {
	if pos > len(d) {
		pos = len(d)
	}
	ls := pos
	for ls > 0 && d[ls-1] != '\n' {
		ls--
	}
	le := ls
	for le < len(d) && (d[le] == ' ' || d[le] == '\t') {
		le++
	}
	return string(d[ls:le])
}

// Truncate shortens s to max runes adding an ellipsis.
func Truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
