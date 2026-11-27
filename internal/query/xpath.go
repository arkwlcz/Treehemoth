package query

import (
	"strconv"
	"strings"

	"treehemoth/internal/apperr"
)

// ParseXPath parses an XPath subset:
//
//	/a/b, //b, *, node(), text() (ignored), [n], [last()], [last()-n],
//	[@a], [@a='v'], [b='v'], [b/c>5], [contains(@a,'v')], [starts-with(b,'v')],
//	[matches(.,'re')], [not(@a)], conditions joined with "and".
func ParseXPath(expr string) (*Query, error) {
	s := strings.TrimSpace(expr)
	if s == "" {
		return nil, apperr.New("query.empty")
	}
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	q := &Query{}
	i := 0
	for i < len(s) {
		axis := Child
		switch {
		case strings.HasPrefix(s[i:], "//"):
			axis = Descendant
			i += 2
		case s[i] == '/':
			i++
		default:
			return nil, apperr.New("query.syntax", "pos", i)
		}
		j := i
		for j < len(s) && s[j] != '/' && s[j] != '[' {
			j++
		}
		name := strings.TrimSpace(s[i:j])
		i = j
		switch {
		case name == "":
			if i >= len(s) && len(q.Steps) == 0 {
				return q, nil // "/" alone: document
			}
			return nil, apperr.New("query.emptyStep", "pos", i)
		case name == "text()" || name == ".":
			continue
		case name == "node()":
			name = "*"
		case strings.HasPrefix(name, "@"):
			return nil, apperr.New("query.attrStep")
		case strings.HasPrefix(name, "child::"):
			name = name[7:]
		case strings.HasPrefix(name, "descendant::"):
			name = name[12:]
			axis = Descendant
		}
		st := Step{Axis: axis, Name: name}
		for i < len(s) && s[i] == '[' {
			end, err := matchBracket(s, i)
			if err != nil {
				return nil, err
			}
			if err := xpathPredicate(&st, strings.TrimSpace(s[i+1:end])); err != nil {
				return nil, err
			}
			i = end + 1
		}
		q.Steps = append(q.Steps, st)
	}
	return q, nil
}

func xpathPredicate(st *Step, inner string) error {
	if n, err := strconv.Atoi(inner); err == nil {
		if n < 1 {
			return apperr.New("query.badIndex", "index", inner)
		}
		st.HasIndex, st.Index = true, n-1
		return nil
	}
	compact := strings.ReplaceAll(inner, " ", "")
	if compact == "last()" {
		st.HasIndex, st.Index = true, -1
		return nil
	}
	if strings.HasPrefix(compact, "last()-") {
		if n, err := strconv.Atoi(compact[7:]); err == nil && n >= 0 {
			st.HasIndex, st.Index = true, -1-n
			return nil
		}
	}
	for _, part := range splitTop(inner, " and ") {
		p, err := xpathCond(strings.TrimSpace(part))
		if err != nil {
			return err
		}
		st.Preds = append(st.Preds, p)
	}
	return nil
}

func xpathField(f string) string {
	f = strings.TrimSpace(f)
	if f == "." || f == "text()" {
		return ""
	}
	f = strings.TrimSuffix(f, "/text()")
	return strings.TrimPrefix(f, "./")
}

func xpathCond(c string) (Pred, error) {
	for _, fn := range []struct{ name, op string }{{"contains(", "contains"}, {"starts-with(", "starts"}, {"matches(", "regex"}} {
		if strings.HasPrefix(c, fn.name) && strings.HasSuffix(c, ")") {
			args := splitTop(c[len(fn.name):len(c)-1], ",")
			if len(args) != 2 {
				return Pred{}, apperr.New("query.badFunction", "expr", c)
			}
			v, _ := unquote(args[1])
			p := Pred{Field: xpathField(args[0]), Op: fn.op, Value: v}
			return p, p.compile()
		}
	}
	if strings.HasPrefix(c, "not(") && strings.HasSuffix(c, ")") {
		return Pred{Field: xpathField(c[4 : len(c)-1]), Op: "notexists"}, nil
	}
	l, op, r, found := splitComparison(c)
	if !found {
		if c == "" {
			return Pred{}, apperr.New("query.emptyPredicate")
		}
		return Pred{Field: xpathField(c), Op: "exists"}, nil
	}
	if op == "==" {
		op = "="
	}
	if op == "=~" {
		op = "regex"
	}
	v, _ := unquote(r)
	p := Pred{Field: xpathField(l), Op: op, Value: v}
	return p, p.compile()
}
