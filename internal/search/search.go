// Package search performs full-text search directly on the mapped bytes.
package search

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"treehemoth/internal/apperr"
)

// Options configures a search.
type Options struct {
	Text          string `json:"text"`
	CaseSensitive bool   `json:"caseSensitive"`
	WholeWord     bool   `json:"wholeWord"`
	Regex         bool   `json:"regex"`
	Limit         int    `json:"limit"`
	From          int64  `json:"from"` // optional range
	To            int64  `json:"to"`   // 0 = end of data
}

// Hit is one match with context.
type Hit struct {
	Offset int64  `json:"offset"`
	Length int    `json:"length"`
	Line   int64  `json:"line"`
	Before string `json:"before"`
	Match  string `json:"match"`
	After  string `json:"after"`
}

const (
	chunk   = 16 << 20
	overlap = 64 << 10
	ctxLen  = 60
)

func clean(b []byte) string {
	s := strings.ToValidUTF8(string(b), "")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, s)
}

func snippet(d []byte, off, n int) (string, string, string) {
	a := off - ctxLen
	if a < 0 {
		a = 0
	}
	for a > 0 && a < off && !utf8.RuneStart(d[a]) {
		a++
	}
	b := off + n + ctxLen
	if b > len(d) {
		b = len(d)
	}
	for b < len(d) && b > off+n && !utf8.RuneStart(d[b]) {
		b--
	}
	m := off + n
	if m-off > 300 {
		m = off + 300
	}
	return clean(d[a:off]), clean(d[off:m]), clean(d[off+n : b])
}

// Find searches data. progress receives fraction 0..1.
func Find(ctx context.Context, data []byte, opt Options, progress func(float64)) ([]Hit, bool, error) {
	if opt.Text == "" {
		return nil, false, apperr.New("search.empty")
	}
	if opt.Limit <= 0 {
		opt.Limit = 1000
	}
	lo, hi := int(opt.From), len(data)
	if opt.To > 0 && int(opt.To) < hi {
		hi = int(opt.To)
	}
	if lo < 0 || lo > hi {
		lo = 0
	}
	var hits []Hit
	line, lineAt := int64(1), 0
	lineOf := func(off int) int64 {
		line += int64(bytes.Count(data[lineAt:off], []byte{'\n'}))
		lineAt = off
		return line
	}
	add := func(off, n int) bool {
		if len(hits) >= opt.Limit {
			return false
		}
		b, m, a := snippet(data, off, n)
		hits = append(hits, Hit{Offset: int64(off), Length: n, Line: lineOf(off), Before: b, Match: m, After: a})
		return true
	}
	total := float64(hi - lo + 1)
	lastReport := lo

	if opt.CaseSensitive && !opt.WholeWord && !opt.Regex {
		needle := []byte(opt.Text)
		pos := lo
		for pos < hi {
			k := bytes.Index(data[pos:hi], needle)
			if k < 0 {
				break
			}
			off := pos + k
			if off-lastReport > 64<<20 {
				if ctx.Err() != nil {
					return hits, false, ctx.Err()
				}
				if progress != nil {
					progress(float64(off-lo) / total)
				}
				lastReport = off
			}
			if !add(off, len(needle)) {
				return hits, true, nil
			}
			pos = off + len(needle)
		}
		return hits, false, nil
	}

	pat := opt.Text
	if !opt.Regex {
		pat = regexp.QuoteMeta(pat)
	}
	if opt.WholeWord {
		pat = `\b(?:` + pat + `)\b`
	}
	if !opt.CaseSensitive {
		pat = "(?i)" + pat
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return nil, false, apperr.New("search.badRegex", "detail", err.Error())
	}
	for cs := lo; cs < hi; {
		if ctx.Err() != nil {
			return hits, false, ctx.Err()
		}
		if progress != nil {
			progress(float64(cs-lo) / total)
		}
		ce := cs + chunk
		last := ce >= hi
		if last {
			ce = hi
		}
		accept := ce - overlap
		if last {
			accept = ce
		}
		for _, loc := range re.FindAllIndex(data[cs:ce], -1) {
			if loc[1] == loc[0] {
				continue
			}
			off := cs + loc[0]
			if off >= accept {
				break
			}
			if !add(off, loc[1]-loc[0]) {
				return hits, true, nil
			}
		}
		if last {
			break
		}
		cs = accept
	}
	return hits, false, nil
}
