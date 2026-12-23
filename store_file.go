// Copyright (c) 2026 Neomantra Corp.

//go:build !js && !tinygo

package ntconsole

import (
	"os"
	"path/filepath"
	"strings"
)

type fileStore struct {
	path  string
	max   int
	count int // entries in the file, or -1 until known
}

// NewFileStore returns a Store backed by the file at path, one entry per line.
// Append creates the parent directory, and rewrites the file to its newest max
// entries once it holds more than max (max <= 0 means no cap).
func NewFileStore(path string, max int) Store {
	return &fileStore{path: path, max: max, count: -1}
}

// readLines returns the non-empty lines of the file; a missing file is empty.
func (f *fileStore) readLines() ([]string, error) {
	data, err := os.ReadFile(f.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var lines []string
	for _, l := range strings.Split(string(data), "\n") {
		if l = strings.TrimRight(l, "\r"); l != "" {
			lines = append(lines, l)
		}
	}
	return lines, nil
}

func (f *fileStore) Load() ([]string, error) {
	lines, err := f.readLines()
	if err != nil {
		return nil, err
	}
	f.count = len(lines)
	if f.max > 0 && len(lines) > f.max {
		lines = lines[len(lines)-f.max:]
	}
	return lines, nil
}

func (f *fileStore) Append(entry string) error {
	if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
		return err
	}
	if f.count < 0 {
		lines, err := f.readLines()
		if err != nil {
			return err
		}
		f.count = len(lines)
	}
	fh, err := os.OpenFile(f.path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	line := entry + "\n"
	if unfinished(fh) {
		line = "\n" + line
	}
	_, werr := fh.WriteString(line)
	if cerr := fh.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	f.count++
	if f.max > 0 && f.count > f.max {
		return f.compact()
	}
	return nil
}

// unfinished reports whether the file's last line has no newline: it was
// edited by hand, or a write was cut short.
func unfinished(fh *os.File) bool {
	info, err := fh.Stat()
	if err != nil || info.Size() == 0 {
		return false
	}
	var last [1]byte
	_, err = fh.ReadAt(last[:], info.Size()-1)
	return err == nil && last[0] != '\n'
}

// compact rewrites the file to its newest max entries, via a temp file and
// rename so a crash never leaves a truncated history.
func (f *fileStore) compact() error {
	lines, err := f.readLines()
	if err != nil {
		return err
	}
	if len(lines) > f.max {
		lines = lines[len(lines)-f.max:]
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, f.path); err != nil {
		os.Remove(tmp)
		return err
	}
	f.count = len(lines)
	return nil
}
