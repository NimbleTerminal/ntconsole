// Copyright (c) 2026 Neomantra Corp.

//go:build !js && !tinygo

package remote

import (
	"bytes"
	"encoding/json"
)

// Version is the protocol version the hello carries.
const Version = 1

// Protocol names the wire format in the greeting.
const Protocol = "ntconsole.remote/v1"

// Stable refusal codes. Reason carries the human-readable detail.
const (
	CodeBadRequest = "bad_request"
	CodeBusy       = "busy"
	CodeFull       = "full"
)

// Event types: the Ev of an [Event].
const (
	EvAck     = "ack"     // a line was taken (ID)
	EvRefused = "refused" // a line or request was not taken (ID, Code, Reason)
	EvLog     = "log"     // a line the console's log committed (Kind, Text, Seq)
	EvState   = "state"   // the host's state changed (Busy, Asking, Note)
	EvPong    = "pong"    // the answer to a ping
)

// Event is one line the server sends after its hello. Which fields are set
// depends on Ev.
type Event struct {
	Ev     string `json:"ev"`
	ID     string `json:"id,omitempty"`
	Code   string `json:"code,omitempty"`
	Reason string `json:"reason,omitempty"`
	Kind   string `json:"kind,omitempty"` // a log line's kind: echo, output, error, info or remote
	Text   string `json:"text,omitempty"`
	Seq    uint64 `json:"seq,omitempty"` // log lines are numbered from 1 by the hub
	Busy   bool   `json:"busy,omitempty"`
	Asking bool   `json:"asking,omitempty"`
	Note   string `json:"note,omitempty"`
}

// stateWire is a state event as sent: busy and asking are always there.
type stateWire struct {
	Ev     string `json:"ev"`
	Busy   bool   `json:"busy"`
	Asking bool   `json:"asking"`
	Note   string `json:"note,omitempty"`
}

// encode is e as one protocol line, newline included.
func encode(e Event) []byte {
	var v any = e
	if e.Ev == EvState {
		v = stateWire{Ev: e.Ev, Busy: e.Busy, Asking: e.Asking, Note: e.Note}
	}
	b, err := json.Marshal(v)
	if err != nil { // strings and numbers only: cannot happen
		b = []byte(`{"ev":"refused","code":"bad_request","reason":"encoding failed"}`)
	}
	return append(b, '\n')
}

// Hello is the first line the server sends.
type Hello struct {
	V        int    `json:"v"`
	App      string `json:"app"`
	Protocol string `json:"protocol"`
}

// request is a line the client sends.
type request struct {
	Op   string          `json:"op"`
	Text string          `json:"text,omitempty"`
	ID   json.RawMessage `json:"id,omitempty"`
}

// Client operations: the Op of a request.
const (
	opLine = "line"
	opPing = "ping"
)

// Unmarshal has already validated JSON syntax. Inspect the token without
// converting numbers to floats or normalizing string escapes.
func (r request) validID() bool {
	if len(r.ID) == 0 {
		return true
	}
	c := r.ID[0]
	return c == '"' || c == '-' || ('0' <= c && c <= '9')
}

// Keep raw IDs on the wire. The Go client sends string IDs and its
// public Event remains comparable with a string ID.
type response struct {
	Ev     string          `json:"ev"`
	ID     json.RawMessage `json:"id,omitempty"`
	Code   string          `json:"code,omitempty"`
	Reason string          `json:"reason,omitempty"`
}

func (r response) line() []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(r); err != nil {
		return encode(Event{Ev: EvRefused, Code: CodeBadRequest, Reason: "encoding failed"})
	}
	return buf.Bytes()
}
