package query

import (
	"strconv"
	"strings"

	"treehemoth/internal/apperr"
)

// ParseJSONPath parses a JSONPath subset:
//
//	$, .name, ['name'], [n], [-n], [*], .*, ..name, ..*, ..[n],
//	[?(@.a)], [?(!@.a)], [?(@.a.b == 'x' && @.c > 3)], [?(@.name =~ /re/)]
func ParseJSONPath(expr string) (*Query, error) {
	s := strings.TrimSpace(expr)
	if s == "" {
		return nil, apperr.New("query.empty")
	}
	if s[0] != '$' {
		if s[0] == '.' || s[0] == '[' {
			s = "$" + s
		} else {
			s = "$." + s
		}
	}
	q := &Query{FromTopValues: true}
	i := 1
	for i < len(s) {
		axis := Child
		if strings.HasPrefix(s[i:], "..") {
			axis = Descendant
			i += 2
		} else if s[i] == '.' {
			i++
		} else if s[i] != '[' {
			return nil, apperr.New("query.syntax", "pos", i)
		}
		if i < len(s) && s[i] == '[' {
			end, err := matchBracket(s, i)
			if err != nil {
				return nil, err
			}
			st, err := jsonBracket(strings.TrimSpace(s[i+1 : end]))
			if err != nil {
				return nil, err
			}
			st.Axis = axis
			q.Steps = append(q.Steps, st)
			i = end + 1
			continue
		}
		j := i
		for j < len(s) && s[j] != '.' && s[j] != '[' {
			j++
		}
		name := s[i:j]
		if name == "" {
			return nil, apperr.New("query.emptyStep", "pos", i)
		}
		q.Steps = append(q.Steps, Step{Axis: axis, Name: name})
		i = j
	}
	return q, nil
}

func jsonBracket(inner string) (Step, error) {
	if inner == "*" {
		return Step{Name: "*"}, nil
	}
	if v, quoted := unquote(inner); quoted {
		return Step{Name: v}, nil
	}
	if n, err := strconv.Atoi(inner); err == nil {
		return Step{Name: "*", HasIndex: true, Index: n}, nil
	}
	if strings.HasPrefix(inner, "?(") && strings.HasSuffix(inner, ")") {
		st := Step{Name: "*"}
		for _, part := range splitTop(inner[2:len(inner)-1], "&&") {
			p, err := jsonCond(strings.TrimSpace(part))
			if err != nil {
				return st, err
			}
			st.Preds = append(st.Preds, p)
		}
		return st, nil
	}
	return Step{}, apperr.New("query.unsupported", "expr", inner)
}

func jsonField(f string) (string, error) {
	f = strings.TrimSpace(f)
	if !strings.HasPrefix(f, "@") {
		return "", apperr.New("query.expectedAt", "expr", f)
	}
	f = f[1:]
	var segs []string
	for len(f) > 0 {
		switch {
		case f[0] == '.':
			f = f[1:]
			j := 0
			for j < len(f) && f[j] != '.' && f[j] != '[' {
				j++
			}
			segs = append(segs, f[:j])
			f = f[j:]
		case f[0] == '[':
			end, err := matchBracket(f, 0)
			if err != nil {
				return "", err
			}
			v, _ := unquote(f[1:end])
			segs = append(segs, v)
			f = f[end+1:]
		default:
			return "", apperr.New("query.syntax", "expr", f)
		}
	}
	return strings.Join(segs, "/"), nil
}

func jsonCond(c string) (Pred, error) {
	if strings.HasPrefix(c, "!") {
		f, err := jsonField(c[1:])
		return Pred{Field: f, Op: "notexists"}, err
	}
	l, op, r, found := splitComparison(c)
	f, err := jsonField(l)
	if err != nil {
		return Pred{}, err
	}
	if !found {
		return Pred{Field: f, Op: "exists"}, nil
	}
	switch op {
	case "==":
		op = "="
	case "=~":
		op = "regex"
		r = strings.TrimSpace(r)
		flags := ""
		if strings.HasPrefix(r, "/") {
			k := strings.LastIndex(r, "/")
			if k > 0 {
				flags = r[k+1:]
				r = r[1:k]
			}
		} else {
			r, _ = unquote(r)
		}
		if strings.Contains(flags, "i") {
			r = "(?i)" + r
		}
		p := Pred{Field: f, Op: op, Value: r}
		return p, p.compile()
	}
	v, _ := unquote(r)
	return Pred{Field: f, Op: op, Value: v}, nil
}
