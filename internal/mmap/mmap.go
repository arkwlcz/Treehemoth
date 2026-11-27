// Package mmap maps whole files read-only into memory.
//
// Mapping lets the OS page data in lazily: opening a multi-gigabyte file is
// instant and only the regions we actually touch are read from disk.
package mmap

import (
	"os"

	"treehemoth/internal/apperr"
)

// File is a read-only memory mapped file.
type File struct {
	Path  string
	Data  []byte
	unmap func() error
}

// Open maps the file at path.
func Open(path string) (*File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, apperr.New("file.open", "path", path, "detail", err.Error())
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, apperr.New("file.open", "path", path, "detail", err.Error())
	}
	if st.IsDir() {
		return nil, apperr.New("file.isDir", "path", path)
	}
	size := st.Size()
	if size == 0 {
		return &File{Path: path, Data: []byte{}}, nil
	}
	if int64(int(size)) != size {
		return nil, apperr.New("file.tooLarge", "path", path)
	}
	data, unmap, err := mapFile(f, int(size))
	if err != nil {
		return nil, apperr.New("file.mmap", "path", path, "detail", err.Error())
	}
	return &File{Path: path, Data: data, unmap: unmap}, nil
}

// Close unmaps the file. Data must not be used afterwards.
func (m *File) Close() error {
	if m == nil {
		return nil
	}
	m.Data = nil
	if m.unmap != nil {
		u := m.unmap
		m.unmap = nil
		return u()
	}
	return nil
}
