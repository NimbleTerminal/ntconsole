// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import "strings"

// Store persists history entries. Implementations hold one entry per line,
// oldest first. Entries never contain line breaks (see [History.Add]).
type Store interface {
	// Load returns the stored entries, oldest first.
	Load() ([]string, error)
	// Append persists one new entry after the existing ones.
	Append(entry string) error
}

// History is the recall list behind the prompt: Up/Down navigation that keeps
// the line being typed and walks only the entries starting with it, reverse
// (substring) search, and persistence through a [Store].
// It is not safe for concurrent use.
type History struct {
	max     int
	store   Store
	entries []string
	pos     int    // navigation index; len(entries) means "not navigating"
	draft   string // the line typed before the first Prev
}

// NewHistory returns a History that keeps at most max entries (max <= 0 means
// no cap), loaded from s. On a load error it returns an empty, usable History
// together with the error, for the host to log.
func NewHistory(max int, s Store) (*History, error) {
	h := &History{max: max, store: s}
	loaded, err := s.Load()
	if err != nil {
		h.pos = 0
		return h, err
	}
	h.entries = append(h.entries, loaded...)
	h.trim()
	h.pos = len(h.entries)
	return h, nil
}

// trim drops the oldest entries beyond the cap.
func (h *History) trim() {
	if h.max > 0 && len(h.entries) > h.max {
		h.entries = append([]string(nil), h.entries[len(h.entries)-h.max:]...)
	}
}

// Add records a submitted line and resets navigation. Line breaks in entry
// become single spaces so every entry stays one line in the store. Blank
// entries and repeats of the newest entry are skipped. A store error is
// returned, but the in-memory history is still updated.
func (h *History) Add(entry string) error {
	h.ResetNav()
	entry = flattenEntry(entry)
	if entry == "" {
		return nil
	}
	if n := len(h.entries); n > 0 && h.entries[n-1] == entry {
		return nil
	}
	h.entries = append(h.entries, entry)
	h.trim()
	h.pos = len(h.entries)
	return h.store.Append(entry)
}

// flattenEntry replaces each run of line breaks with one space and trims
// surrounding whitespace.
func flattenEntry(s string) string {
	if strings.ContainsAny(s, "\r\n") {
		s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == '\r' || r == '\n' }), " ")
	}
	return strings.TrimSpace(s)
}

// Prev steps back to the previous (older) entry that starts with the draft.
// On the first step it saves draft, both as the prefix the walk matches
// (case-sensitive; an empty draft matches every entry) and so
// [History.Next] can restore it. At the oldest match it returns that entry
// and false. With no match at all it returns draft and false.
func (h *History) Prev(draft string) (string, bool) {
	n := len(h.entries)
	if h.pos >= n {
		h.draft = draft
		h.pos = n
	}
	for i := h.pos - 1; i >= 0; i-- {
		if strings.HasPrefix(h.entries[i], h.draft) {
			h.pos = i
			return h.entries[i], true
		}
	}
	if h.pos < n {
		return h.entries[h.pos], false
	}
	return h.draft, false
}

// Next steps forward to the next (newer) entry that starts with the draft.
// Past the newest match it returns the draft saved by [History.Prev]. When
// not navigating it returns "" and false.
func (h *History) Next() (string, bool) {
	n := len(h.entries)
	if h.pos >= n {
		return "", false
	}
	for i := h.pos + 1; i < n; i++ {
		if strings.HasPrefix(h.entries[i], h.draft) {
			h.pos = i
			return h.entries[i], true
		}
	}
	h.pos = n
	return h.draft, true
}

// ResetNav leaves navigation, so the next Prev starts from the newest entry.
func (h *History) ResetNav() {
	h.pos = len(h.entries)
	h.draft = ""
}

// Search looks backwards for the newest entry containing query, considering
// indexes below from (pass len(Entries()) to start from the newest, or a
// previous result's index to find the next older match). An empty query
// matches nothing.
func (h *History) Search(query string, from int) (entry string, index int, ok bool) {
	if query == "" {
		return "", -1, false
	}
	if from > len(h.entries) {
		from = len(h.entries)
	}
	for i := from - 1; i >= 0; i-- {
		if strings.Contains(h.entries[i], query) {
			return h.entries[i], i, true
		}
	}
	return "", -1, false
}

// Entries returns a copy of the entries, oldest first.
func (h *History) Entries() []string {
	return append([]string(nil), h.entries...)
}
