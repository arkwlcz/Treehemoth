package query

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"treehemoth/internal/format"
)

// Engine evaluates queries against a document, streaming results.
type Engine struct {
	Doc      format.Document
	Ctx      context.Context
	Progress func(pos int64) // optional, called periodically
	visited  int
}

type stop struct{}

func (e *Engine) tick(pos int64) {
	e.visited++
	if e.visited&2047 == 0 {
		if e.Ctx != nil && e.Ctx.Err() != nil {
			panic(stop{})
		}
		if e.Progress != nil {
			e.Progress(pos)
		}
	}
}

// MatchName compares a step name with a node name (namespace-prefix tolerant).
func MatchName(step, name string) bool {
	if step == "*" || step == name {
		return true
	}
	if !strings.Contains(step, ":") {
		if i := strings.IndexByte(name, ':'); i >= 0 {
			return name[i+1:] == step
		}
	}
	return false
}

// Run evaluates q and returns at most limit matches (limit<=0: unlimited).
func (e *Engine) Run(q *Query, limit int) (out []format.Span, truncated bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(stop); ok {
				err = e.Ctx.Err()
				return
			}
			panic(r)
		}
	}()
	seen := map[int64]bool{}
	dedupe := false
	for _, s := range q.Steps {
		if s.Axis == Descendant {
			dedupe = true
		}
	}
	emit := func(s format.Span) bool {
		if dedupe {
			if seen[s.Start] {
				return true
			}
			seen[s.Start] = true
		}
		if limit > 0 && len(out) >= limit {
			truncated = true
			return false
		}
		out = append(out, s)
		return true
	}
	root := e.Doc.Root()
	if q.FromTopValues {
		var walkErr error
		e.children(root, func(c format.Span) bool {
			ok, err := e.step(q, 0, c, emit)
			if err != nil {
				walkErr = err
				return false
			}
			return ok
		})
		return out, truncated, walkErr
	}
	_, err = e.step(q, 0, root, emit)
	return out, truncated, err
}

// children iterates direct children; f returns false to stop.
func (e *Engine) children(parent format.Span, f func(format.Span) bool) error {
	pos, err := e.Doc.ChildrenStart(parent)
	if err != nil {
		return err
	}
	for {
		c, next, ok, err := e.Doc.NextChild(parent, pos)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		e.tick(c.Start)
		if !f(c) {
			return nil
		}
		pos = next
	}
}

func (e *Engine) step(q *Query, i int, node format.Span, emit func(format.Span) bool) (bool, error) {
	if i == len(q.Steps) {
		return emit(node), nil
	}
	s := q.Steps[i]
	next := func(c format.Span) (bool, error) { return e.step(q, i+1, c, emit) }
	if s.Axis == Descendant {
		return e.descOrSelf(node, func(d format.Span) (bool, error) { return e.childStep(s, d, next) })
	}
	return e.childStep(s, node, next)
}

func (e *Engine) descOrSelf(node format.Span, f func(format.Span) (bool, error)) (bool, error) {
	cont, err := f(node)
	if err != nil || !cont {
		return cont, err
	}
	var inner error
	cont = true
	err = e.children(node, func(c format.Span) bool {
		cont, inner = e.descOrSelf(c, f)
		return cont && inner == nil
	})
	if inner != nil {
		return false, inner
	}
	return cont, err
}

func (e *Engine) matches(s Step, c format.Span) bool {
	if s.Name != "*" && !MatchName(s.Name, e.Doc.Name(c)) {
		return false
	}
	for i := range s.Preds {
		v, ok := Resolve(e.Doc, c, s.Preds[i].Field)
		if !s.Preds[i].eval(v, ok) {
			return false
		}
	}
	return true
}

func (e *Engine) childStep(s Step, parent format.Span, f func(format.Span) (bool, error)) (bool, error) {
	cont := true
	var inner error
	if s.HasIndex && s.Index < 0 {
		var all []format.Span
		err := e.children(parent, func(c format.Span) bool {
			if e.matches(s, c) {
				all = append(all, c)
			}
			return true
		})
		if err != nil {
			return false, err
		}
		k := len(all) + s.Index
		if k >= 0 && k < len(all) {
			return f(all[k])
		}
		return true, nil
	}
	count := 0
	err := e.children(parent, func(c format.Span) bool {
		if !e.matches(s, c) {
			return true
		}
		if s.HasIndex {
			if count == s.Index {
				cont, inner = f(c)
				return false
			}
			count++
			return true
		}
		cont, inner = f(c)
		return cont && inner == nil
	})
	if inner != nil {
		return false, inner
	}
	if err != nil {
		return false, err
	}
	return cont, nil
}

// Resolve reads a relative field ("a/b", "@id", "items/0/name", "") of node.
func Resolve(doc format.Document, node format.Span, field string) (string, bool) {
	cur := node
	if field != "" {
		segs := strings.Split(field, "/")
		for i, seg := range segs {
			if seg == "" || seg == "." || seg == "text()" {
				continue
			}
			if strings.HasPrefix(seg, "@") {
				if i != len(segs)-1 {
					return "", false
				}
				return doc.Attr(cur, seg[1:])
			}
			c, ok := findChild(doc, cur, seg)
			if !ok {
				return "", false
			}
			cur = c
		}
	}
	if v, ok := doc.Value(cur); ok {
		return v, true
	}
	b := doc.Bytes(cur)
	if len(b) > 2048 {
		return string(b[:2048]) + "…", true
	}
	return string(b), true
}

func findChild(doc format.Document, parent format.Span, name string) (format.Span, bool) {
	idx, isNum := -1, false
	if n, err := strconv.Atoi(name); err == nil && n >= 0 {
		idx, isNum = n, true
	}
	pos, err := doc.ChildrenStart(parent)
	if err != nil {
		return format.Span{}, false
	}
	for i := 0; ; i++ {
		c, next, ok, err := doc.NextChild(parent, pos)
		if err != nil || !ok {
			return format.Span{}, false
		}
		n := doc.Name(c)
		if MatchName(name, n) && n != "" {
			return c, true
		}
		if isNum && n == "" && i == idx {
			return c, true
		}
		pos = next
	}
}

// FieldSuggestion is a field path seen in sampled matches.
type FieldSuggestion struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

// SuggestFields inspects sample nodes and proposes relative field paths
// (direct scalar children, attributes and one nested level).
func SuggestFields(doc format.Document, samples []format.Span) []FieldSuggestion {
	counts := map[string]int{}
	order := []string{}
	add := func(p string) {
		if _, ok := counts[p]; !ok {
			order = append(order, p)
		}
		counts[p]++
	}
	var visit func(node format.Span, prefix string, depth int)
	visit = func(node format.Span, prefix string, depth int) {
		info := doc.Info(node, -1)
		for _, a := range info.Attrs {
			if !strings.HasPrefix(a.Name, "xmlns") {
				add(prefix + "@" + a.Name)
			}
		}
		if depth == 0 && info.Scalar && prefix == "" {
			add("")
		}
		pos, err := doc.ChildrenStart(node)
		if err != nil {
			return
		}
		seenHere := map[string]bool{}
		for i := 0; i < 300; i++ {
			c, next, ok, err := doc.NextChild(node, pos)
			if err != nil || !ok {
				break
			}
			pos = next
			name := doc.Name(c)
			if name == "" || seenHere[name] {
				continue
			}
			seenHere[name] = true
			ci := doc.Info(c, int64(i))
			if ci.Scalar {
				add(prefix + name)
				for _, a := range ci.Attrs {
					add(prefix + name + "/@" + a.Name)
				}
			} else if depth < 1 {
				visit(c, prefix+name+"/", depth+1)
			}
		}
	}
	for _, s := range samples {
		visit(s, "", 0)
	}
	out := make([]FieldSuggestion, 0, len(order))
	for _, p := range order {
		out = append(out, FieldSuggestion{Path: p, Count: counts[p]})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}
