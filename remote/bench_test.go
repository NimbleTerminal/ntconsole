// Copyright (c) 2026 Neomantra Corp.

//go:build !js && !tinygo

package remote

import "testing"

// A line of the log published to four clients, and taken by each.
func BenchmarkHubLog(b *testing.B) {
	h := NewHub(1)
	var clients [4]<-chan Event
	for i := range clients {
		events, cancel := h.Subscribe()
		defer cancel()
		clients[i] = events
	}
	b.ReportAllocs()
	for b.Loop() {
		h.Log("output", "the gate to the north is open")
		for _, events := range clients {
			if _, ok := <-events; !ok {
				b.Fatal("a client was dropped")
			}
		}
	}
}

// A request read, submitted and answered, less the socket.
func BenchmarkHandle(b *testing.B) {
	s, h := &Server{}, discard{NewHub(0)}
	line := []byte(`{"op":"line","text":"open the north gate","id":"17"}`)
	b.ReportAllocs()
	for b.Loop() {
		s.handle(line, h, func(r response) {
			if r.Ev != EvAck || len(r.line()) == 0 {
				b.Fatalf("%+v", r)
			}
		})
	}
}

// discard is a host that takes every line.
type discard struct{ *Hub }

func (discard) Submit(string) error { return nil }
