// Package query implements a small, format-independent path query engine.
//
// Query languages (XPath subset, JSONPath subset, ...) are parsed into the
// same AST of Steps, then evaluated against any format.Document. A format
// only declares which language it uses (Format.QueryLanguage).
package query

import (
	"regexp"
	"strconv"
	"strings"

	"treehemoth/internal/apperr"
)

// Axis of a step.
type Axis int

const (
	Child Axis = iota
	Descendant
)

// Pred is a condition evaluated on a node's field.
type Pred struct {
	Field string // relative path: "a/b", "@attr", "" = node value
	Op    string // exists notexists = != < <= > >= contains starts regex
	Value string
	re    *regexp.Regexp
}

// Step selects children (or descendants) by name, predicates and index.
type Step struct {
	Axis     Axis
	Name     string // "*" = any
	Preds    []Pred
	HasIndex bool
	Index    int // >=0 from start, <0 from end (-1 = last)
}

// Query is a parsed path.
type Query struct {
	Steps []Step
	// FromTopValues starts from the document's top-level values ("$" in
	// JSONPath) instead of the document node ("/" in XPath).
	FromTopValues bool
}

// Parser parses a query string.
type Parser func(string) (*Query, error)

var parsers = map[string]Parser{}

// RegisterLanguage adds a query language.
func RegisterLanguage(name string, p Parser) { parsers[name] = p }

func init() {
	RegisterLanguage("xpath", ParseXPath)
	RegisterLanguage("jsonpath", ParseJSONPath)
}

// Parse parses expr with the named language.
func Parse(lang, expr string) (*Query, error) {
	p, ok := parsers[lang]
	if !ok {
		return nil, apperr.New("query.unknownLanguage", "lang", lang)
	}
	return p(expr)
}

func (p *Pred) compile() error {
	if p.Op == "regex" {
		re, err := regexp.Compile(p.Value)
		if err != nil {
			return apperr.New("query.badRegex", "detail", err.Error())
		}
		p.re = re
	}
	return nil
}

func (p *Pred) eval(val string, ok bool) bool {
	switch p.Op {
	case "exists":
		return ok
	case "notexists":
		return !ok
	}
	if !ok {
		return false
	}
	switch p.Op {
	case "contains":
		return strings.Contains(val, p.Value)
	case "starts":
		return strings.HasPrefix(val, p.Value)
	case "regex":
		return p.re != nil && p.re.MatchString(val)
	}
	a, e1 := strconv.ParseFloat(strings.TrimSpace(val), 64)
	b, e2 := strconv.ParseFloat(strings.TrimSpace(p.Value), 64)
	if e1 == nil && e2 == nil {
		switch p.Op {
		case "=":
			return a == b
		case "!=":
			return a != b
		case "<":
			return a < b
		case "<=":
			return a <= b
		case ">":
			return a > b
		case ">=":
			return a >= b
		}
		return false
	}
	c := strings.Compare(val, p.Value)
	switch p.Op {
	case "=":
		return c == 0
	case "!=":
		return c != 0
	case "<":
		return c < 0
	case "<=":
		return c <= 0
	case ">":
		return c > 0
	case ">=":
		return c >= 0
	}
	return false
}

// matchBracket returns the index of the ']' matching s[i]=='['.
func matchBracket(s string, i int) (int, error) {
	depth := 0
	var quote byte
	for j := i; j < len(s); j++ {
		c := s[j]
		if quote != 0 {
			if c == '\\' {
				j++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '[', '(':
			depth++
		case ']', ')':
			depth--
			if depth == 0 {
				if c != ']' {
					return 0, apperr.New("query.syntax", "pos", j)
				}
				return j, nil
			}
		}
	}
	return 0, apperr.New("query.unclosedBracket", "pos", i)
}

// splitTop splits s on sep outside quotes and parentheses.
func splitTop(s, sep string) []string {
	var out []string
	depth := 0
	var quote byte
	last := 0
	for j := 0; j < len(s); j++ {
		c := s[j]
		if quote != 0 {
			if c == '\\' {
				j++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		}
		if depth == 0 && strings.HasPrefix(s[j:], sep) {
			out = append(out, s[last:j])
			j += len(sep) - 1
			last = j + 1
		}
	}
	return append(out, s[last:])
}

func unquote(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '\'' || v[0] == '"') && v[len(v)-1] == v[0] {
		inner := v[1 : len(v)-1]
		inner = strings.ReplaceAll(inner, "\\"+string(v[0]), string(v[0]))
		inner = strings.ReplaceAll(inner, `\\`, `\`)
		return inner, true
	}
	return v, false
}

var compareOps = []string{"!=", "<=", ">=", "==", "=~", "=", "<", ">"}

// splitComparison finds a comparison operator outside quotes.
func splitComparison(s string) (left, op, right string, found bool) {
	var quote byte
	for j := 0; j < len(s); j++ {
		c := s[j]
		if quote != 0 {
			if c == '\\' {
				j++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		for _, o := range compareOps {
			if strings.HasPrefix(s[j:], o) {
				return strings.TrimSpace(s[:j]), o, strings.TrimSpace(s[j+len(o):]), true
			}
		}
	}
	return s, "", "", false
}
