package jsonfmt

import (
	"encoding/json"
	"strconv"
	"strings"

	"treehemoth/internal/apperr"
	"treehemoth/internal/format"
)

var _ format.Editor = (*Doc)(nil)

func (x *Doc) Capabilities(n format.NodeInfo) format.Caps {
	if n.Kind == format.KindDocument {
		return format.Caps{}
	}
	s := n.Span()
	_, _, hasKey := x.split(s)
	c := format.Caps{
		SetValue: n.Scalar,
		Rename:   hasKey,
		Delete:   true,
		EditRaw:  n.End-n.Start <= 4<<20,
	}
	if n.Scalar {
		c.ValueTypes = []string{"string", "number", "bool", "null"}
	}
	if n.Kind == format.KindObject || n.Kind == format.KindArray {
		c.AppendChild = true
		c.ChildNeedsName = n.Kind == format.KindObject
	}
	return c
}

func encodeValue(value, typ string) (string, error) {
	switch typ {
	case "string":
		return Quote(value), nil
	case "number":
		v := strings.TrimSpace(value)
		if _, err := strconv.ParseFloat(v, 64); err != nil || !json.Valid([]byte(v)) {
			return "", apperr.New("edit.invalidNumber", "value", value)
		}
		return v, nil
	case "bool":
		v := strings.ToLower(strings.TrimSpace(value))
		if v != "true" && v != "false" {
			return "", apperr.New("edit.invalidBool", "value", value)
		}
		return v, nil
	case "null":
		return "null", nil
	}
	return "", apperr.New("edit.invalidType", "type", typ)
}

func (x *Doc) SetValue(n format.NodeInfo, value, typ string) ([]format.Patch, error) {
	if !n.Scalar {
		return nil, apperr.New("edit.notScalar")
	}
	enc, err := encodeValue(value, typ)
	if err != nil {
		return nil, err
	}
	v := x.ValueSpan(n.Span())
	return []format.Patch{{Start: v.Start, End: v.End, Data: enc}}, nil
}

func (x *Doc) Rename(n format.NodeInfo, name string) ([]format.Patch, error) {
	k, _, ok := x.split(n.Span())
	if !ok {
		return nil, apperr.New("edit.cannotRename")
	}
	return []format.Patch{{Start: k.Start, End: k.End, Data: Quote(name)}}, nil
}

func (x *Doc) Delete(n format.NodeInfo, parent format.Span) ([]format.Patch, error) {
	if n.Kind == format.KindDocument {
		return nil, apperr.New("edit.cannotDelete")
	}
	if parent.IsRoot() {
		return []format.Patch{{Start: n.Start, End: n.End}}, nil
	}
	d := x.d
	// previous non-space char
	p := int(n.Start) - 1
	for p >= 0 && format.IsSpace(d[p]) {
		p--
	}
	if p >= 0 && d[p] == ',' {
		return []format.Patch{{Start: int64(p), End: n.End}}, nil
	}
	// first child: remove following comma too
	q := int(n.End)
	for q < len(d) && format.IsSpace(d[q]) {
		q++
	}
	if q < len(d) && d[q] == ',' {
		q++
		for q < len(d) && format.IsSpace(d[q]) {
			q++
		}
		return []format.Patch{{Start: n.Start, End: int64(q)}}, nil
	}
	return []format.Patch{{Start: n.Start, End: n.End}}, nil
}

func validate(raw string) (string, error) {
	r := strings.TrimSpace(raw)
	if r == "" || !json.Valid([]byte(r)) {
		var v any
		err := json.Unmarshal([]byte(r), &v)
		detail := ""
		if err != nil {
			detail = err.Error()
		}
		return "", apperr.New("edit.invalidJson", "detail", detail)
	}
	return r, nil
}

func (x *Doc) ReplaceRaw(n format.NodeInfo, raw string) ([]format.Patch, error) {
	r, err := validate(raw)
	if err != nil {
		return nil, err
	}
	v := x.ValueSpan(n.Span())
	return []format.Patch{{Start: v.Start, End: v.End, Data: r}}, nil
}

func (x *Doc) AppendChild(parent format.NodeInfo, name, raw string) ([]format.Patch, error) {
	if parent.Kind != format.KindObject && parent.Kind != format.KindArray {
		return nil, apperr.New("edit.notContainer")
	}
	r, err := validate(raw)
	if err != nil {
		return nil, err
	}
	if parent.Kind == format.KindObject {
		if name == "" {
			return nil, apperr.New("edit.nameRequired")
		}
		r = Quote(name) + ": " + r
	}
	v := x.ValueSpan(parent.Span())
	closePos := int(v.End) - 1
	last := closePos - 1
	for last > int(v.Start) && format.IsSpace(x.d[last]) {
		last--
	}
	if !parent.HasChildren {
		ind := format.LineIndent(x.d, int(v.Start))
		multiline := strings.Contains(string(x.d[v.Start:v.End]), "\n")
		if multiline {
			return []format.Patch{{Start: v.Start + 1, End: int64(closePos), Data: "\n" + ind + "  " + r + "\n" + ind}}, nil
		}
		return []format.Patch{{Start: v.Start + 1, End: int64(closePos), Data: r}}, nil
	}
	insertAt := last + 1
	between := string(x.d[insertAt:closePos])
	if strings.Contains(between, "\n") {
		ind := format.LineIndent(x.d, last)
		return []format.Patch{{Start: int64(insertAt), End: int64(insertAt), Data: ",\n" + ind + r}}, nil
	}
	return []format.Patch{{Start: int64(insertAt), End: int64(insertAt), Data: ", " + r}}, nil
}
