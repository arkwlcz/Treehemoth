// Package tools implements the helper utilities available from the Tools
// menu: JSON / XML beautifier, minifier and validator, bcrypt hashing and JWT
// signature verification. Everything here works on in-memory text.
package tools

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"treehemoth/internal/apperr"
	"treehemoth/internal/format/xmlfmt"
)

// Validation is the result of validating a document.
type Validation struct {
	Valid   bool   `json:"valid"`
	Message string `json:"message"` // technical parser message (English)
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Offset  int    `json:"offset"` // byte offset of the error
	Values  int    `json:"values"` // JSON: top-level values, XML: elements
	Root    string `json:"root"`   // JSON: kind of first value, XML: root element
	Size    int    `json:"size"`
}

// Position converts a byte offset to 1-based line and column (in runes).
func Position(text string, off int) (int, int) {
	if off > len(text) {
		off = len(text)
	}
	if off < 0 {
		off = 0
	}
	before := text[:off]
	line := strings.Count(before, "\n") + 1
	ls := strings.LastIndexByte(before, '\n') + 1
	return line, utf8.RuneCountInString(before[ls:]) + 1
}

// IndentUnit maps "2", "4", "tab" to an indentation string.
func IndentUnit(s string) string {
	switch s {
	case "tab", "\t":
		return "\t"
	case "4":
		return "    "
	case "1":
		return " "
	}
	return "  "
}

func jsonKind(raw []byte) string {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 {
		return ""
	}
	switch b[0] {
	case '{':
		return "object"
	case '[':
		return "array"
	case '"':
		return "string"
	case 't', 'f':
		return "bool"
	case 'n':
		return "null"
	}
	return "number"
}

// splitJSON decodes all top-level values (JSON or JSON Lines).
func splitJSON(text string) ([]json.RawMessage, Validation) {
	v := Validation{Size: len(text)}
	dec := json.NewDecoder(strings.NewReader(text))
	var out []json.RawMessage
	for {
		var r json.RawMessage
		err := dec.Decode(&r)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			off := int(dec.InputOffset())
			var se *json.SyntaxError
			if errors.As(err, &se) {
				off = int(se.Offset) - 1
			} else if errors.Is(err, io.ErrUnexpectedEOF) {
				off = len(text)
			}
			if off < 0 {
				off = 0
			}
			v.Message = err.Error()
			v.Offset = off
			v.Line, v.Column = Position(text, off)
			return nil, v
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		v.Message = "empty document"
		v.Line, v.Column = 1, 1
		return nil, v
	}
	v.Valid = true
	v.Values = len(out)
	v.Root = jsonKind(out[0])
	return out, v
}

// ValidateJSON validates JSON or JSON Lines text.
func ValidateJSON(text string) Validation {
	_, v := splitJSON(text)
	return v
}

func invalid(code string, v Validation) error {
	return apperr.New(code, "line", v.Line, "column", v.Column, "detail", v.Message)
}

// FormatJSON pretty-prints JSON (each top-level value separately for JSON Lines).
func FormatJSON(text, indent string) (string, error) {
	vals, v := splitJSON(text)
	if !v.Valid {
		return "", invalid("tools.invalidJson", v)
	}
	unit := IndentUnit(indent)
	var b bytes.Buffer
	for i, r := range vals {
		if i > 0 {
			b.WriteByte('\n')
		}
		if err := json.Indent(&b, r, "", unit); err != nil {
			return "", apperr.New("tools.invalidJson", "detail", err.Error())
		}
	}
	return b.String(), nil
}

// MinifyJSON removes insignificant whitespace (JSON Lines stay one value per line).
func MinifyJSON(text string) (string, error) {
	vals, v := splitJSON(text)
	if !v.Valid {
		return "", invalid("tools.invalidJson", v)
	}
	var b bytes.Buffer
	for i, r := range vals {
		if i > 0 {
			b.WriteByte('\n')
		}
		if err := json.Compact(&b, r); err != nil {
			return "", apperr.New("tools.invalidJson", "detail", err.Error())
		}
	}
	return b.String(), nil
}

// ValidateXML checks well-formedness (single root, matching tags, entities).
func ValidateXML(text string) Validation {
	v := Validation{Size: len(text)}
	dec := xml.NewDecoder(strings.NewReader(text))
	dec.Strict = true
	dec.Entity = xml.HTMLEntity
	depth, roots, elems := 0, 0, 0
	fail := func(msg string) Validation {
		v.Message = msg
		v.Line, v.Column = dec.InputPos()
		v.Offset = int(dec.InputOffset())
		return v
	}
	for {
		t, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			msg := err.Error()
			var se *xml.SyntaxError
			if errors.As(err, &se) {
				msg = se.Msg
			}
			return fail(msg)
		}
		switch tt := t.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if roots > 1 {
					return fail("more than one root element")
				}
				v.Root = tt.Name.Local
				if tt.Name.Space != "" && !strings.Contains(tt.Name.Space, "/") && !strings.Contains(tt.Name.Space, ":") {
					v.Root = tt.Name.Space + ":" + tt.Name.Local
				}
			}
			depth++
			elems++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(tt)) > 0 {
				return fail("text outside of the root element")
			}
		}
	}
	if roots == 0 {
		return fail("no root element")
	}
	if depth != 0 {
		return fail("unexpected end of document")
	}
	v.Valid = true
	v.Values = elems
	return v
}

// FormatXML pretty-prints well-formed XML.
func FormatXML(text, indent string) (string, error) {
	if v := ValidateXML(text); !v.Valid {
		return "", invalid("tools.invalidXml", v)
	}
	return xmlfmt.Indent([]byte(text), IndentUnit(indent))
}

// MinifyXML removes whitespace between markup of well-formed XML.
func MinifyXML(text string) (string, error) {
	if v := ValidateXML(text); !v.Valid {
		return "", invalid("tools.invalidXml", v)
	}
	return xmlfmt.Minify([]byte(text))
}
