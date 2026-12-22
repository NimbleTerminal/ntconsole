// Copyright (c) 2026 Neomantra Corp.

//go:build !js && !tinygo

package remote

import (
	"slices"
	"sync"

	"nimbleterminal.dev/ntconsole"
)

// DefaultHubQueue is the events a [Hub] holds for one subscriber that has
// not taken them yet, when NewHub is given no size.
const DefaultHubQueue = 256

// Hub fans events out to subscribers, each through a bounded queue: one
// that falls behind by a full queue is dropped (its channel closed), so
// publishing never blocks. It numbers log lines and remembers the last
// state, which a new subscriber gets first. A host can implement
// [Host.Subscribe] with it. It is safe for concurrent use.
type Hub struct {
	size int

	mu    sync.Mutex
	subs  []chan Event
	seq   uint64
	state *Event
}

// NewHub returns a hub whose subscribers' queues hold size events; zero or
// less means DefaultHubQueue.
func NewHub(size int) *Hub {
	if size <= 0 {
		size = DefaultHubQueue
	}
	return &Hub{size: size}
}

// Subscribe returns a channel of the events published from now on, the last
// state first if there was one. The channel is closed by cancel, or by the
// hub when the subscriber falls a full queue behind. cancel is safe to call
// more than once.
func (h *Hub) Subscribe() (events <-chan Event, cancel func()) {
	ch := make(chan Event, h.size)
	h.mu.Lock()
	if h.state != nil {
		ch <- *h.state
	}
	h.subs = append(h.subs, ch)
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if i := slices.Index(h.subs, ch); i >= 0 {
			h.subs = slices.Delete(h.subs, i, i+1)
			close(ch)
		}
	}
}

// Log publishes a line the log committed, numbering it.
func (h *Hub) Log(kind, text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq++
	h.publishLocked(Event{Ev: EvLog, Kind: kind, Text: text, Seq: h.seq})
}

// State publishes the host's state when it differs from the last one.
func (h *Hub) State(busy, asking bool, note string) {
	e := Event{Ev: EvState, Busy: busy, Asking: asking, Note: note}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.state != nil && *h.state == e {
		return
	}
	h.state = &e
	h.publishLocked(e)
}

// Publish sends e to every subscriber as it is.
func (h *Hub) Publish(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.publishLocked(e)
}

// publishLocked sends e to every subscriber that has room and drops the
// others. The caller holds h.mu.
func (h *Hub) publishLocked(e Event) {
	h.subs = slices.DeleteFunc(h.subs, func(ch chan Event) bool {
		select {
		case ch <- e:
			return false
		default:
			close(ch) // fallen behind: dropped
			return true
		}
	})
}

// FollowLog publishes every line l commits from now on (see
// [ntconsole.Log.Observe]) until stop is called.
func (h *Hub) FollowLog(l *ntconsole.Log) (stop func()) {
	return l.Observe(func(e ntconsole.Entry) { h.Log(e.Kind.String(), e.Text) })
}
