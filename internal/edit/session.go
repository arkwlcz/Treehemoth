// Package edit keeps a list of pending modifications (patches) and writes a
// new file by streaming the original mapped bytes interleaved with patches.
// The original file is never modified in place.
package edit

import (
	"bufio"
	"io"
	"sort"
	"sync"

	"treehemoth/internal/apperr"
	"treehemoth/internal/format"
)

// Change is one user operation (may consist of several patches).
type Change struct {
	ID      int            `json:"id"`
	Op      string         `json:"op"` // setValue rename delete editRaw appendChild
	Target  string         `json:"target"`
	Start   int64          `json:"start"`
	End     int64          `json:"end"`
	Patches []format.Patch `json:"patches"`
}

// Session holds pending changes.
type Session struct {
	mu      sync.Mutex
	nextID  int
	changes []Change
}

func overlaps(a, b format.Patch) bool {
	return a.Start < b.End && b.Start < a.End
}

// Add queues a change after checking it does not conflict with existing ones.
func (s *Session) Add(c Change) (Change, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ex := range s.changes {
		for _, p := range ex.Patches {
			for _, q := range c.Patches {
				if overlaps(p, q) {
					return Change{}, apperr.New("edit.conflict", "id", ex.ID)
				}
			}
		}
	}
	s.nextID++
	c.ID = s.nextID
	s.changes = append(s.changes, c)
	return c, nil
}

// Remove reverts a change by id.
func (s *Session) Remove(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range s.changes {
		if c.ID == id {
			s.changes = append(s.changes[:i], s.changes[i+1:]...)
			return
		}
	}
}

// Clear drops all changes.
func (s *Session) Clear() {
	s.mu.Lock()
	s.changes = nil
	s.mu.Unlock()
}

// List returns a copy of pending changes.
func (s *Session) List() []Change {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Change, len(s.changes))
	copy(out, s.changes)
	return out
}

// Len returns number of changes.
func (s *Session) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.changes)
}

// Write streams src with all patches applied into w.
func (s *Session) Write(src []byte, w io.Writer, progress func(float64)) error {
	s.mu.Lock()
	type ordered struct {
		p   format.Patch
		seq int
	}
	var all []ordered
	for _, c := range s.changes {
		for _, p := range c.Patches {
			all = append(all, ordered{p, len(all)})
		}
	}
	s.mu.Unlock()
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i].p, all[j].p
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		ai, bi := a.Start == a.End, b.Start == b.End
		if ai != bi {
			return ai // insertions first
		}
		return all[i].seq < all[j].seq
	})
	bw := bufio.NewWriterSize(w, 1<<20)
	var pos int64
	total := float64(len(src) + 1)
	copyRange := func(a, b int64) error {
		for a < b {
			e := a + 32<<20
			if e > b {
				e = b
			}
			if _, err := bw.Write(src[a:e]); err != nil {
				return err
			}
			a = e
			if progress != nil {
				progress(float64(a) / total)
			}
		}
		return nil
	}
	for _, o := range all {
		p := o.p
		if p.Start < pos || p.End > int64(len(src)) {
			return apperr.New("edit.conflict", "offset", p.Start)
		}
		if err := copyRange(pos, p.Start); err != nil {
			return err
		}
		if _, err := bw.WriteString(p.Data); err != nil {
			return err
		}
		pos = p.End
	}
	if err := copyRange(pos, int64(len(src))); err != nil {
		return err
	}
	return bw.Flush()
}
