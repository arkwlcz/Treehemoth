//go:build !unix && !windows

package mmap

import (
	"io"
	"os"
)

// Fallback for platforms without mmap: read the whole file.
func mapFile(f *os.File, size int) ([]byte, func() error, error) {
	buf := make([]byte, size)
	if _, err := io.ReadFull(f, buf); err != nil {
		return nil, nil, err
	}
	return buf, func() error { return nil }, nil
}
