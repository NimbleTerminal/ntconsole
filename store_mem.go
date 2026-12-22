// Copyright (c) 2026 Neomantra Corp.

package ntconsole

type memoryStore struct {
	entries []string
}

// NewMemoryStore returns a Store that keeps entries in memory only. It suits
// tests and hosts with nowhere to persist.
func NewMemoryStore() Store { return &memoryStore{} }

func (m *memoryStore) Load() ([]string, error) {
	return append([]string(nil), m.entries...), nil
}

func (m *memoryStore) Append(entry string) error {
	m.entries = append(m.entries, entry)
	return nil
}
