// Copyright (c) 2026 Neomantra Corp.

//go:build !js && !tinygo

package remote

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

// A server answers every request once, with the request's id, in one line of
// JSON, and gives its host only lines that are one line of plain text.
func FuzzServerRequests(f *testing.F) {
	for _, s := range []string{
		`{"op":"line","text":"speed 9","id":"1"}`, `{"op":"ping","id":7}`, `{"op":"ping"}` + "\n" + `{"op":"nope","id":-1e9}`,
		`{"op":"line","text":"a\nb","id":"x"}`, `{"op":"line","text":"\u009b31m"}`, `{"op":"line","text":"\u202e"}`, `{"op":"line","id":{"a":1}}`, `{"op":1,"id":[2]}`,
		`{"op":"line","text":"no"}`, `{not json`, `[]`, "\n\n", `{"op":1,"id":"<\u2028>"}`, strings.Repeat("x", 300) + "\n{}",
	} {
		f.Add([]byte(s + "\n"))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		const most = 256
		s := &Server{MaxLine: most}
		h := &fakeHost{Hub: NewHub(1)}
		r := bufio.NewReaderSize(bytes.NewReader(data), 16)
		for at := 0; ; {
			line, err := readLine(r, s.maxLine())
			want, _, found := bytes.Cut(data[at:], []byte("\n"))
			switch {
			case err == nil && (!found || !bytes.Equal(line, want)):
				t.Fatalf("read %q, want %q", line, want)
			case errors.Is(err, errTooLong) && len(want) <= most:
				t.Fatalf("%d bytes are too long, of at most %d", len(want), most)
			case errors.Is(err, io.EOF) && found:
				t.Fatalf("%q was not read", want)
			}
			if err != nil {
				return
			}
			at += len(line) + 1

			var replies []response
			s.handle(line, h, func(e response) { replies = append(replies, e) })
			for _, l := range h.lines {
				if i := strings.IndexFunc(l, func(r rune) bool {
					return unicode.IsControl(r) && r != '\t' || unicode.In(r, unicode.Zl, unicode.Zp, unicode.Bidi_Control)
				}); i >= 0 || !utf8.ValidString(l) {
					t.Fatalf("the host was given %q", l)
				}
			}
			if len(replies) != 1 {
				t.Fatalf("%d replies to %q", len(replies), line)
			}
			out := replies[0].line()
			var got struct {
				Ev string
				ID json.RawMessage
			}
			if err := json.Unmarshal(out, &got); err != nil || bytes.IndexByte(out, '\n') != len(out)-1 {
				t.Fatalf("the reply to %q is %q: %v", line, out, err)
			}
			if !strings.Contains("ack refused pong", got.Ev) || got.Ev == "" {
				t.Fatalf("the reply to %q is a %q", line, got.Ev)
			}
			if len(got.ID) > 0 && strings.ContainsRune("{[tf", rune(got.ID[0])) {
				t.Fatalf("the reply to %q has id %s", line, got.ID)
			}
			var req request
			if json.Unmarshal(line, &req) == nil && req.validID() && !sameJSON(got.ID, req.ID) {
				t.Fatalf("the reply to id %s has id %s", req.ID, got.ID)
			}
		}
	})
}

// sameJSON compares two values as they are written, numbers included.
func sameJSON(a, b json.RawMessage) bool {
	var x, y bytes.Buffer
	return len(a) == 0 && len(b) == 0 || json.Compact(&x, a) == nil && json.Compact(&y, b) == nil && bytes.Equal(x.Bytes(), y.Bytes())
}

// readConn is a connection whose other end sent data and hung up.
type readConn struct{ *bytes.Reader }

func (readConn) Write(p []byte) (int, error)      { return len(p), nil }
func (readConn) Close() error                     { return nil }
func (readConn) LocalAddr() net.Addr              { return pipeAddr{} }
func (readConn) RemoteAddr() net.Addr             { return pipeAddr{} }
func (readConn) SetDeadline(time.Time) error      { return nil }
func (readConn) SetReadDeadline(time.Time) error  { return nil }
func (readConn) SetWriteDeadline(time.Time) error { return nil }

// A client takes whatever a server sends: Events ends, after no more events
// than lines, and Err says why.
func FuzzClientEvents(f *testing.F) {
	const hello = `{"v":1,"app":"game","protocol":"ntconsole.remote/v1"}` + "\n"
	for _, s := range []string{
		"", `{"ev":"log","kind":"output","text":"hi","seq":1}` + "\n" + `{"ev":"state","busy":true}` + "\n", "{}\n{", "null\n", `{"ev":1}` + "\n", `{"seq":-1}` + "\n",
	} {
		f.Add([]byte(hello + s))
		f.Add([]byte(s))
	}
	f.Add([]byte(`{"ev":"refused","reason":"too many clients"}` + "\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := NewClient(readConn{bytes.NewReader(data)})
		if err != nil {
			return
		}
		events := 0
		for range c.Events() {
			events++
		}
		if most := bytes.Count(data, []byte("\n")) - 1; events > most {
			t.Fatalf("%d events from %d lines", events, most)
		}
		if c.Err() == nil {
			t.Fatal("no reason for the end")
		}
	})
}

// A line that passes the gate runs as the gate judged it, and no other runs.
func FuzzGate(f *testing.F) {
	for _, line := range []string{
		"/speed 5", "/SP\u00a05", `/say it's "me"`, "/stop", "/stop now", "hello", " /trust edits", "/", "//speed", `/speed "5`, "/off", "/help", "/nope",
		"/ſp\r\n5", "/go\x00", "/\xff", "/x\x1b[2J\u202e",
	} {
		f.Add(line)
	}
	f.Fuzz(func(t *testing.T, line string) { newJudged(t).runs(t, line) })
}
