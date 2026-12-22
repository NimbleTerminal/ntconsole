// Copyright (c) 2026 Neomantra Corp.

//go:build !js && !tinygo

package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"strconv"
	"sync"
	"time"
	"unicode"
)

// Host is the console a [Server] drives; the embedding program implements
// it.
type Host interface {
	// Submit runs line as if it had been typed and entered, or queues it to
	// run so. It returns an error, whose text the client is sent, when the
	// console cannot take the line. It is called from the server's
	// goroutines, concurrently for several clients.
	Submit(line string) error
	// Subscribe returns the events to send a client (log lines and state
	// changes; [Hub.Subscribe] makes them) and the func that ends them. A
	// closed channel drops the client. The channel must never make the
	// host wait: [Hub] drops a subscriber that falls behind.
	Subscribe() (events <-chan Event, cancel func())
}

// Server limits, the defaults of a zero [Server].
const (
	DefaultMaxClients   = 4
	DefaultMaxLine      = 16 << 10 // bytes in one request line
	DefaultWriteTimeout = 5 * time.Second
	DefaultIdleTimeout  = 10 * time.Minute
	defaultQueue        = 16 // replies waiting to be written to one client
)

// Server serves the protocol. Its zero value is ready to use.
type Server struct {
	// App names the program in the hello; empty means "ntconsole".
	App string
	// MaxClients caps the clients connected at once; one more is sent a
	// refusal and hung up on. Zero means DefaultMaxClients.
	MaxClients int
	// MaxLine caps a request line in bytes; a client that sends a longer
	// one is sent a refusal and hung up on. Zero means DefaultMaxLine.
	MaxLine int
	// WriteTimeout bounds one write to a client; a client that does not
	// read for that long is dropped. Zero means DefaultWriteTimeout.
	WriteTimeout time.Duration
	// IdleTimeout drops a client that sends nothing (a ping counts) for that
	// long. Zero means DefaultIdleTimeout.
	IdleTimeout time.Duration
	// Notify, when set, is told of clients coming and going ("client
	// connected", "client disconnected", "client dropped: ...", "client
	// refused: ..."). It is called from the server's goroutines.
	Notify func(msg string)
}

// Serve serves the protocol on l with a zero [Server].
func Serve(ctx context.Context, l net.Listener, h Host) error {
	var s Server
	return s.Serve(ctx, l, h)
}

// Serve accepts clients on l and serves each until it hangs up, is dropped,
// or ctx ends. It closes l. It returns nil once ctx has ended and every
// client is gone, or the listener's error.
func (s *Server) Serve(ctx context.Context, l net.Listener, h Host) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		active int
	)
	defer wg.Wait()
	for {
		conn, err := l.Accept()
		if err != nil {
			ended := ctx.Err() != nil // l was closed for it
			cancel()                  // hang up on the clients
			if ended {
				return nil
			}
			_ = l.Close()
			return err
		}
		mu.Lock()
		full := active >= s.maxClients()
		if !full {
			active++
		}
		mu.Unlock()
		if full {
			wg.Add(1)
			go func() {
				defer wg.Done()
				s.refuse(conn, "too many clients")
			}()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.serveConn(ctx, conn, h)
			mu.Lock()
			active--
			mu.Unlock()
		}()
	}
}

func (s *Server) maxClients() int {
	if s.MaxClients > 0 {
		return s.MaxClients
	}
	return DefaultMaxClients
}

func (s *Server) maxLine() int {
	if s.MaxLine > 0 {
		return s.MaxLine
	}
	return DefaultMaxLine
}

func (s *Server) writeTimeout() time.Duration {
	if s.WriteTimeout > 0 {
		return s.WriteTimeout
	}
	return DefaultWriteTimeout
}

func (s *Server) idleTimeout() time.Duration {
	if s.IdleTimeout > 0 {
		return s.IdleTimeout
	}
	return DefaultIdleTimeout
}

func (s *Server) notify(msg string) {
	if s.Notify != nil {
		s.Notify(msg)
	}
}

// write sends one line to conn within the write timeout.
func (s *Server) write(conn net.Conn, line []byte) error {
	if err := conn.SetWriteDeadline(time.Now().Add(s.writeTimeout())); err != nil {
		return err
	}
	_, err := conn.Write(line)
	return err
}

// refuse tells a client there is no room for it and hangs up.
func (s *Server) refuse(conn net.Conn, reason string) {
	s.notify("client refused: " + reason)
	_ = s.write(conn, encode(Event{Ev: EvRefused, Code: CodeFull, Reason: reason}))
	_ = conn.Close()
}

// serveConn serves one client: a writer goroutine sends the hello, then
// replies and the host's events; this goroutine reads requests.
func (s *Server) serveConn(ctx context.Context, conn net.Conn, h Host) {
	events, unsubscribe := h.Subscribe()
	defer unsubscribe()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	s.notify("client connected")

	replies := make(chan []byte, defaultQueue)
	done := make(chan struct{})
	var dropped sync.Once
	drop := func(why string) {
		dropped.Do(func() { s.notify("client dropped: " + why) })
		_ = conn.Close()
	}
	hello, _ := json.Marshal(Hello{V: Version, App: s.app(), Protocol: Protocol})
	wrote := make(chan struct{})
	send := func(line []byte) bool {
		err := s.write(conn, line)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			drop("too slow")
		} else if err != nil {
			_ = conn.Close()
		}
		return err == nil
	}
	go func() {
		defer close(wrote)
		if !send(append(hello, '\n')) {
			return
		}
		for {
			var line []byte
			select {
			case <-done:
				return
			case line = <-replies:
			case ev, ok := <-events:
				if !ok {
					drop("too slow")
					return
				}
				line = encode(ev)
			}
			if !send(line) {
				return
			}
		}
	}()
	// A reply waits for room: a client that sends faster than it reads
	// stops being read until the writer catches up, or is dropped by the
	// write timeout.
	reply := func(e response) {
		select {
		case replies <- e.line():
		case <-wrote:
		}
	}

	r := bufio.NewReader(conn)
	for {
		if err := conn.SetReadDeadline(time.Now().Add(s.idleTimeout())); err != nil {
			break
		}
		line, err := readLine(r, s.maxLine())
		if errors.Is(err, os.ErrDeadlineExceeded) {
			drop("idle")
			break
		}
		if errors.Is(err, errTooLong) {
			reply(response{Ev: EvRefused, Code: CodeBadRequest, Reason: "line too long"})
			break
		}
		if err != nil {
			break
		}
		s.handle(line, h, reply)
	}
	close(done)
	<-wrote
	// Replies the writer did not get to, such as the refusal of a line too
	// long, are written before hanging up.
	for {
		select {
		case e := <-replies:
			if s.write(conn, e) == nil {
				continue
			}
		default:
		}
		break
	}
	_ = conn.Close()
	s.notify("client disconnected")
}

func (s *Server) app() string {
	if s.App != "" {
		return s.App
	}
	return "ntconsole"
}

// handle answers one request.
func (s *Server) handle(line []byte, h Host, reply func(response)) {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		// A field type error can leave a valid correlation ID.
		if !req.validID() {
			req.ID = nil
		}
		reply(response{Ev: EvRefused, ID: req.ID, Code: CodeBadRequest, Reason: "bad request: " + err.Error()})
		return
	}
	if !req.validID() {
		reply(response{Ev: EvRefused, Code: CodeBadRequest, Reason: "id must be a number or string"})
		return
	}
	switch req.Op {
	case opPing:
		reply(response{Ev: EvPong, ID: req.ID})
	case opLine:
		if why := notOneLine(req.Text); why != "" {
			reply(response{Ev: EvRefused, ID: req.ID, Code: CodeBadRequest, Reason: why})
			return
		}
		if err := h.Submit(req.Text); err != nil {
			reply(response{Ev: EvRefused, ID: req.ID, Code: CodeBusy, Reason: err.Error()})
			return
		}
		reply(response{Ev: EvAck, ID: req.ID})
	default:
		reply(response{Ev: EvRefused, ID: req.ID, Code: CodeBadRequest, Reason: "unknown op " + strconv.Quote(req.Op)})
	}
}

// notOneLine says why text is not one line of plain text, or "": a line
// break (U+2028 and U+2029 too), another control character (C0, DEL, C1; a
// tab is fine) or a bidirectional control, which could make the line read
// as something else (U+202A–202E, U+2066–2069, and the marks U+200E,
// U+200F and U+061C). The host never gets such a line.
func notOneLine(text string) string {
	for _, r := range text {
		switch {
		case r == '\r' || r == '\n' || r == '\u2028' || r == '\u2029':
			return "one line only: the text has a line break"
		case r == '\t':
		case unicode.IsControl(r):
			return "the text has a control character " + strconv.QuoteRune(r)
		case r >= '\u202a' && r <= '\u202e', r >= '\u2066' && r <= '\u2069', r == '\u200e', r == '\u200f', r == '\u061c':
			return "the text has a bidirectional control " + strconv.QuoteRune(r)
		}
	}
	return ""
}

// errTooLong is readLine's error for a line over the limit.
var errTooLong = errors.New("line too long")

// readLine reads one line of at most max bytes, without its newline. A last
// line with no newline is not a request.
func readLine(r *bufio.Reader, max int) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		buf = append(buf, chunk...)
		if len(buf) > max+1 { // max bytes and the newline

			return nil, errTooLong
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case err != nil:
			return nil, err
		}
		return buf[:len(buf)-1], nil
	}
}
