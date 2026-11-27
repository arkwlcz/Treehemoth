package xmlfmt

import (
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strings"

	"treehemoth/internal/apperr"
	"treehemoth/internal/format"
)

var _ format.Editor = (*Doc)(nil)

var nameRe = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_.\-]*(:[\p{L}_][\p{L}\p{N}_.\-]*)?$`)

// EscapeText escapes character data.
func EscapeText(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

func (x *Doc) Capabilities(n format.NodeInfo) format.Caps {
	if n.Kind == format.KindDocument {
		return format.Caps{}
	}
	return format.Caps{
		SetValue:       n.Scalar,
		Rename:         true,
		Delete:         true,
		EditRaw:        n.End-n.Start <= 4<<20,
		AppendChild:    true,
		ChildNeedsName: true,
		ValueTypes:     []string{"text"},
	}
}

func (x *Doc) SetValue(n format.NodeInfo, value, _ string) ([]format.Patch, error) {
	if !n.Scalar {
		return nil, apperr.New("edit.notScalar")
	}
	d := x.d
	te, self, err := scanTag(d, int(n.Start), int(n.End))
	if err != nil {
		return nil, err
	}
	esc := EscapeText(value)
	if self {
		tag := strings.TrimSpace(string(d[n.Start : te-1]))
		tag = strings.TrimSuffix(tag, "/")
		tag = strings.TrimRight(tag, " \t\r\n")
		return []format.Patch{{Start: n.Start, End: n.End, Data: tag + ">" + esc + "</" + n.Name + ">"}}, nil
	}
	cs := x.closeStart(n.Span())
	return []format.Patch{{Start: int64(te), End: int64(cs), Data: esc}}, nil
}

func (x *Doc) Rename(n format.NodeInfo, name string) ([]format.Patch, error) {
	name = strings.TrimSpace(name)
	if !nameRe.MatchString(name) {
		return nil, apperr.New("edit.invalidName", "name", name)
	}
	old := tagName(x.d, int(n.Start))
	ps := []format.Patch{{Start: n.Start + 1, End: n.Start + 1 + int64(len(old)), Data: name}}
	_, self, err := scanTag(x.d, int(n.Start), int(n.End))
	if err != nil {
		return nil, err
	}
	if !self {
		cs := int64(x.closeStart(n.Span()))
		ps = append(ps, format.Patch{Start: cs + 2, End: cs + 2 + int64(len(old)), Data: name})
	}
	return ps, nil
}

func (x *Doc) Delete(n format.NodeInfo, _ format.Span) ([]format.Patch, error) {
	if n.Kind == format.KindDocument {
		return nil, apperr.New("edit.cannotDelete")
	}
	st := int(n.Start)
	p := st
	for p > 0 && (x.d[p-1] == ' ' || x.d[p-1] == '\t') {
		p--
	}
	if p > 0 && x.d[p-1] == '\n' {
		p--
		if p > 0 && x.d[p-1] == '\r' {
			p--
		}
		st = p
	}
	return []format.Patch{{Start: int64(st), End: n.End}}, nil
}

// ValidateFragment checks that raw is a single well-formed element.
func ValidateFragment(raw string) error {
	dec := xml.NewDecoder(strings.NewReader(raw))
	dec.Strict = true
	dec.Entity = xml.HTMLEntity
	depth, roots := 0, 0
	for {
		t, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return apperr.New("edit.invalidXml", "detail", err.Error())
		}
		switch tt := t.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(tt)) != "" {
				return apperr.New("edit.xmlTextOutside")
			}
		}
	}
	if roots != 1 || depth != 0 {
		return apperr.New("edit.xmlSingleRoot")
	}
	return nil
}

func (x *Doc) ReplaceRaw(n format.NodeInfo, raw string) ([]format.Patch, error) {
	r := strings.TrimSpace(raw)
	if err := ValidateFragment(r); err != nil {
		return nil, err
	}
	return []format.Patch{{Start: n.Start, End: n.End, Data: r}}, nil
}

func (x *Doc) AppendChild(parent format.NodeInfo, name, raw string) ([]format.Patch, error) {
	if parent.Kind == format.KindDocument {
		return nil, apperr.New("edit.xmlSingleRoot")
	}
	r := strings.TrimSpace(raw)
	if r == "" {
		name = strings.TrimSpace(name)
		if !nameRe.MatchString(name) {
			return nil, apperr.New("edit.invalidName", "name", name)
		}
		r = "<" + name + "/>"
	} else if err := ValidateFragment(r); err != nil {
		return nil, err
	}
	d := x.d
	ind := format.LineIndent(d, int(parent.Start))
	te, self, err := scanTag(d, int(parent.Start), int(parent.End))
	if err != nil {
		return nil, err
	}
	if self {
		tag := strings.TrimRight(strings.TrimSuffix(strings.TrimSpace(string(d[parent.Start:te-1])), "/"), " \t\r\n")
		return []format.Patch{{Start: parent.Start, End: parent.End,
			Data: tag + ">\n" + ind + "  " + r + "\n" + ind + "</" + parent.Name + ">"}}, nil
	}
	cs := x.closeStart(parent.Span())
	last := cs - 1
	for last >= te && format.IsSpace(d[last]) {
		last--
	}
	insertAt := last + 1
	if !parent.HasChildren {
		// leaf with (maybe) text: put child after text
		return []format.Patch{{Start: int64(insertAt), End: int64(insertAt), Data: "\n" + ind + "  " + r + "\n" + ind}}, nil
	}
	childInd := format.LineIndent(d, last)
	return []format.Patch{{Start: int64(insertAt), End: int64(insertAt), Data: "\n" + childInd + r}}, nil
}
