// Copyright (c) 2026 Neomantra Corp.

//go:build js

package ntconsole

import (
	"errors"
	"strings"
	"syscall/js"
)

type localStore struct {
	key string
	max int
}

// NewLocalStore returns a Store backed by window.localStorage under key,
// holding the entries as one newline-joined string capped to the newest max
// (max <= 0 means no cap). Every JS call is guarded, so a private window or
// blocked storage yields an error instead of a panic.
func NewLocalStore(key string, max int) Store {
	return &localStore{key: key, max: max}
}

var errNoLocalStorage = errors.New("ntconsole: localStorage unavailable")

// guard runs fn, converting a JS exception (a Go panic under syscall/js)
// into an error.
func guard(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			switch v := r.(type) {
			case error:
				err = v
			case string:
				err = errors.New(v)
			default:
				err = errors.New("ntconsole: localStorage access failed")
			}
		}
	}()
	return fn()
}

// storage returns window.localStorage, or an error when it is absent.
func storage() (js.Value, error) {
	ls := js.Global().Get("localStorage")
	if ls.IsUndefined() || ls.IsNull() {
		return js.Undefined(), errNoLocalStorage
	}
	return ls, nil
}

func lsGet(key string) (s string, err error) {
	err = guard(func() error {
		ls, err := storage()
		if err != nil {
			return err
		}
		v := ls.Call("getItem", key)
		if v.Type() == js.TypeString {
			s = v.String()
		}
		return nil
	})
	return s, err
}

func lsSet(key, val string) error {
	return guard(func() error {
		ls, err := storage()
		if err != nil {
			return err
		}
		ls.Call("setItem", key, val)
		return nil
	})
}

func splitEntries(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimRight(l, "\r"); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (l *localStore) Load() ([]string, error) {
	s, err := lsGet(l.key)
	if err != nil {
		return nil, err
	}
	entries := splitEntries(s)
	if l.max > 0 && len(entries) > l.max {
		entries = entries[len(entries)-l.max:]
	}
	return entries, nil
}

func (l *localStore) Append(entry string) error {
	s, err := lsGet(l.key)
	if err != nil {
		return err
	}
	entries := append(splitEntries(s), entry)
	if l.max > 0 && len(entries) > l.max {
		entries = entries[len(entries)-l.max:]
	}
	return lsSet(l.key, strings.Join(entries, "\n"))
}
