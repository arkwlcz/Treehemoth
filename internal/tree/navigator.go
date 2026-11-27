// Package tree provides paged, cached navigation over a format.Document.
//
// Children are enumerated lazily. While scanning, the navigator records a
// sparse checkpoint (child index -> byte position) every cpEvery children, so
// jumping to page N of an array with millions of items, or locating the node
// that contains an arbitrary byte offset, only needs a short scan from the
// nearest checkpoint instead of rescanning from the start.
package tree

import (
	"context"
	"sort"
	"sync"

	"treehemoth/internal/format"
)

const (
	cpEvery    = 128
	maxEntries = 200_000
)

type checkpoint struct {
	idx int64
	pos int64
}

type childIndex struct {
	mu         sync.Mutex
	cps        []checkpoint
	scannedIdx int64 // number of children scanned so far
	scannedPos int64 // position after the last scanned child
	complete   bool
}

// Navigator wraps a document with child-position caches.
type Navigator struct {
	doc   format.Document
	mu    sync.Mutex
	cache map[format.Span]*childIndex
}

// New creates a navigator.
func New(doc format.Document) *Navigator {
	return &Navigator{doc: doc, cache: make(map[format.Span]*childIndex)}
}

// Doc returns the underlying document.
func (n *Navigator) Doc() format.Document { return n.doc }

func (n *Navigator) index(parent format.Span) (*childIndex, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if ci, ok := n.cache[parent]; ok {
		return ci, nil
	}
	start, err := n.doc.ChildrenStart(parent)
	if err != nil {
		return nil, err
	}
	if len(n.cache) >= maxEntries {
		n.cache = make(map[format.Span]*childIndex)
	}
	ci := &childIndex{cps: []checkpoint{{0, start}}, scannedPos: start}
	n.cache[parent] = ci
	return ci, nil
}

// seek returns the scan start for child idx (caller holds ci.mu).
func (ci *childIndex) seek(idx int64) (int64, int64) {
	if idx >= ci.scannedIdx {
		return ci.scannedIdx, ci.scannedPos
	}
	k := sort.Search(len(ci.cps), func(i int) bool { return ci.cps[i].idx > idx }) - 1
	if k < 0 {
		k = 0
	}
	return ci.cps[k].idx, ci.cps[k].pos
}

func (ci *childIndex) record(idx, pos int64) {
	if idx%cpEvery == 0 && ci.cps[len(ci.cps)-1].idx < idx {
		ci.cps = append(ci.cps, checkpoint{idx, pos})
	}
	if idx > ci.scannedIdx {
		ci.scannedIdx = idx
		ci.scannedPos = pos
	}
}

// Page is one page of children.
type Page struct {
	Items   []format.NodeInfo `json:"items"`
	Offset  int64             `json:"offset"`
	HasMore bool              `json:"hasMore"`
	Total   int64             `json:"total"` // -1 when not yet known
}

// Children returns children [offset, offset+limit) of parent.
func (n *Navigator) Children(ctx context.Context, parent format.Span, offset int64, limit int) (*Page, error) {
	ci, err := n.index(parent)
	if err != nil {
		return nil, err
	}
	ci.mu.Lock()
	defer ci.mu.Unlock()
	idx, pos := ci.seek(offset)
	page := &Page{Offset: offset, Total: -1, Items: make([]format.NodeInfo, 0, limit)}
	end := offset + int64(limit)
	for {
		if idx&1023 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if ci.complete && idx >= ci.scannedIdx {
			break
		}
		child, next, ok, err := n.doc.NextChild(parent, pos)
		if err != nil {
			if len(page.Items) > 0 {
				break // show what we have; error surfaces on next page
			}
			return nil, err
		}
		if !ok {
			ci.complete = true
			if idx > ci.scannedIdx {
				ci.scannedIdx = idx
			}
			break
		}
		if idx >= end {
			page.HasMore = true
			break
		}
		if idx >= offset {
			page.Items = append(page.Items, n.doc.Info(child, idx))
		}
		idx++
		pos = next
		ci.record(idx, pos)
	}
	if ci.complete {
		page.Total = ci.scannedIdx
		page.HasMore = offset+int64(len(page.Items)) < ci.scannedIdx
	}
	return page, nil
}

// Count scans all children of parent and returns their number.
func (n *Navigator) Count(ctx context.Context, parent format.Span, progress func(pos int64)) (int64, error) {
	ci, err := n.index(parent)
	if err != nil {
		return 0, err
	}
	ci.mu.Lock()
	defer ci.mu.Unlock()
	if ci.complete {
		return ci.scannedIdx, nil
	}
	idx, pos := ci.scannedIdx, ci.scannedPos
	for {
		if idx&1023 == 0 {
			if ctx.Err() != nil {
				return 0, ctx.Err()
			}
			if progress != nil {
				progress(pos)
			}
		}
		_, next, ok, err := n.doc.NextChild(parent, pos)
		if err != nil {
			return 0, err
		}
		if !ok {
			ci.complete = true
			return idx, nil
		}
		idx++
		pos = next
		ci.record(idx, pos)
	}
}

// childContaining finds the direct child of parent containing offset.
func (n *Navigator) childContaining(parent format.Span, offset int64) (format.Span, int64, bool, error) {
	ci, err := n.index(parent)
	if err != nil {
		return format.Span{}, 0, false, err
	}
	ci.mu.Lock()
	defer ci.mu.Unlock()
	var idx, pos int64
	if offset >= ci.scannedPos {
		idx, pos = ci.scannedIdx, ci.scannedPos
	} else {
		k := sort.Search(len(ci.cps), func(i int) bool { return ci.cps[i].pos > offset }) - 1
		if k < 0 {
			k = 0
		}
		idx, pos = ci.cps[k].idx, ci.cps[k].pos
	}
	for {
		child, next, ok, err := n.doc.NextChild(parent, pos)
		if err != nil {
			return format.Span{}, 0, false, err
		}
		if !ok {
			ci.complete = true
			if idx > ci.scannedIdx {
				ci.scannedIdx = idx
			}
			return format.Span{}, 0, false, nil
		}
		if child.Start > offset {
			return format.Span{}, 0, false, nil
		}
		if offset < child.End {
			return child, idx, true, nil
		}
		idx++
		pos = next
		ci.record(idx, pos)
	}
}

// Locate returns the chain of nodes (from the top level down) containing
// offset. If target is non-nil the descent stops at that exact span.
func (n *Navigator) Locate(offset int64, target *format.Span) ([]format.NodeInfo, error) {
	cur := n.doc.Root()
	var chain []format.NodeInfo
	for depth := 0; depth < 4096; depth++ {
		child, idx, ok, err := n.childContaining(cur, offset)
		if err != nil {
			return chain, err
		}
		if !ok {
			break
		}
		chain = append(chain, n.doc.Info(child, idx))
		if target != nil && child == *target {
			break
		}
		cur = child
	}
	return chain, nil
}

// Path returns path segments for the node span. For formats that address
// siblings by name position (XML) the same-name index is computed.
func (n *Navigator) Path(ctx context.Context, target format.Span) ([]format.PathSegment, error) {
	chain, err := n.Locate(target.Start, &target)
	if err != nil {
		return nil, err
	}
	segs := make([]format.PathSegment, 0, len(chain))
	parent := n.doc.Root()
	for _, c := range chain {
		seg := format.PathSegment{Name: c.Name, Kind: c.Kind, Index: c.Index, NameIndex: -1}
		if n.doc.UsesNameIndex() {
			ni, err := n.nameIndex(ctx, parent, c)
			if err == nil {
				seg.NameIndex = ni
			}
		}
		segs = append(segs, seg)
		parent = c.Span()
	}
	return segs, nil
}

func (n *Navigator) nameIndex(ctx context.Context, parent format.Span, c format.NodeInfo) (int64, error) {
	pos, err := n.doc.ChildrenStart(parent)
	if err != nil {
		return -1, err
	}
	var count int64
	for i := 0; ; i++ {
		if i&1023 == 0 && ctx.Err() != nil {
			return -1, ctx.Err()
		}
		ch, next, ok, err := n.doc.NextChild(parent, pos)
		if err != nil || !ok {
			return -1, err
		}
		if ch.Start >= c.Start {
			return count, nil
		}
		if n.doc.Name(ch) == c.Name {
			count++
		}
		pos = next
	}
}
