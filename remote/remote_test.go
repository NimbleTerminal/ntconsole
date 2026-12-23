// Copyright (c) 2026 Neomantra Corp.

//go:build !js && !tinygo

package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nimbleterminal.dev/ntconsole"
)

// pipeListener is a net.Listener whose connections are net.Pipes.
type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newPipeListener() *pipeListener {
	return &pipeListener{conns: make(chan net.Conn), closed: make(chan struct{})}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr{} }

type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "pipe" }

// dial connects a raw client end.
func (l *pipeListener) dial(t *testing.T) net.Conn {
	t.Helper()
	server, client := net.Pipe()
	select {
	case l.conns <- server:
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not accept")
	}
	t.Cleanup(func() { client.Close() })
	return client
}

// client connects a Client.
func (l *pipeListener) client(t *testing.T) *Client {
	t.Helper()
	c, err := NewClient(l.dial(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// fakeHost takes lines into a list, refusing those that start with "no",
// and serves its hub's events.
type fakeHost struct {
	*Hub
	mu    sync.Mutex
	lines []string
	n     atomic.Int64
}

func (h *fakeHost) Submit(line string) error {
	if strings.HasPrefix(line, "no") {
		return errors.New("not " + line)
	}
	h.mu.Lock()
	h.lines = append(h.lines, line)
	h.mu.Unlock()
	h.n.Add(1)
	return nil
}

// serve runs s over a pipe listener and a fake host until the test ends,
// and checks that Serve then returns nil.
func serve(t *testing.T, s *Server) (*pipeListener, *fakeHost) {
	t.Helper()
	l := newPipeListener()
	h := &fakeHost{Hub: NewHub(0)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, l, h) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Serve: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Serve did not return after its context ended")
		}
	})
	return l, h
}

// next is the next event, failing after a few seconds.
func next(t *testing.T, c *Client) Event {
	t.Helper()
	select {
	case e, ok := <-c.Events():
		if !ok {
			t.Fatalf("the connection ended: %v", c.Err())
		}
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}
	return Event{}
}

// nextOf skips events until one of type ev.
func nextOf(t *testing.T, c *Client, ev string) Event {
	t.Helper()
	for {
		if e := next(t, c); e.Ev == ev {
			return e
		}
	}
}

// waitClosed waits for c's events to end.
func waitClosed(t *testing.T, c *Client) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-c.Events():
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal("the connection did not end")
		}
	}
}

// A line goes to the host and is acked by id; the host's state (the last
// one first, for a client that connects after it) and log lines, numbered,
// come back; ping is answered.
func TestRoundTrip(t *testing.T) {
	l, h := serve(t, &Server{App: "game"})
	h.State(false, false, "idle")
	c := l.client(t)
	if c.Hello() != (Hello{V: 1, App: "game", Protocol: "ntconsole.remote/v1"}) {
		t.Errorf("hello %+v", c.Hello())
	}
	if e := next(t, c); e != (Event{Ev: EvState, Note: "idle"}) {
		t.Errorf("first event %+v, want the last state", e)
	}
	id, err := c.Send("/load")
	if err != nil {
		t.Fatal(err)
	}
	if e := next(t, c); e != (Event{Ev: EvAck, ID: id}) {
		t.Errorf("got %+v, want the ack of %s", e, id)
	}
	h.mu.Lock()
	got := strings.Join(h.lines, "|")
	h.mu.Unlock()
	if got != "/load" {
		t.Errorf("host got %q", got)
	}
	log := ntconsole.NewLog(0)
	stop := h.FollowLog(log)
	log.Add(ntconsole.KindOutput, "load nightly")
	log.Add(ntconsole.KindError, "oops")
	stop()
	log.Add(ntconsole.KindOutput, "unfollowed")
	h.State(true, true, "agent wants to: set the time")
	h.State(true, true, "agent wants to: set the time") // no change: not sent
	if err := c.Ping(); err != nil {
		t.Fatal(err)
	}
	// Replies and the host's events are each in order, not with each other.
	var events []Event
	pong := false
	for range 4 {
		if e := next(t, c); e.Ev == EvPong {
			pong = true
		} else {
			events = append(events, e)
		}
	}
	want := []Event{
		{Ev: EvLog, Kind: "output", Text: "load nightly", Seq: 1},
		{Ev: EvLog, Kind: "error", Text: "oops", Seq: 2},
		{Ev: EvState, Busy: true, Asking: true, Note: "agent wants to: set the time"},
	}
	if !pong || fmt.Sprint(events) != fmt.Sprint(want) {
		t.Errorf("got pong %v and %+v, want %+v", pong, events, want)
	}
}

// The wire form: a state event always says busy and asking.
func TestEncode(t *testing.T) {
	for _, c := range []struct {
		e    Event
		want string
	}{
		{Event{Ev: EvState}, `{"ev":"state","busy":false,"asking":false}`},
		{Event{Ev: EvAck, ID: "3"}, `{"ev":"ack","id":"3"}`},
		{Event{Ev: EvLog, Kind: "info", Text: "hi", Seq: 9}, `{"ev":"log","kind":"info","text":"hi","seq":9}`},
	} {
		if got := strings.TrimSuffix(string(encode(c.e)), "\n"); got != c.want {
			t.Errorf("encode %+v = %s, want %s", c.e, got, c.want)
		}
	}
}

// What the host refuses comes back refused with its reason, as do a line
// with a line break or another control character (never given to the
// host), an unknown op and a request
// that is not JSON; the connection stays.
func TestRefused(t *testing.T) {
	l, h := serve(t, &Server{})
	c := l.client(t)
	id, _ := c.Send("nope")
	if e := next(t, c); e != (Event{Ev: EvRefused, ID: id, Code: "busy", Reason: "not nope"}) {
		t.Errorf("got %+v", e)
	}
	id, _ = c.Send("/load\n/quit")
	if e := next(t, c); e.Ev != EvRefused || e.Code != "bad_request" || e.ID != id || !strings.Contains(e.Reason, "line break") {
		t.Errorf("got %+v", e)
	}
	id, _ = c.Send("/load \x1b[2J")
	if e := next(t, c); e.Ev != EvRefused || e.Code != "bad_request" || e.ID != id || !strings.Contains(e.Reason, "control character") {
		t.Errorf("got %+v", e)
	}
	for _, text := range []string{"a\u2028b", "a\u0085b", "a\u202eb", "a\u2067b", "a\x7fb", "a\u200eb", "a\u200fb", "a\u061cb"} {
		id, _ = c.Send(text)
		if e := next(t, c); e.Ev != EvRefused || e.Code != "bad_request" || e.ID != id {
			t.Errorf("%q: got %+v", text, e)
		}
	}
	id, _ = c.Send("tab\there")
	if e := next(t, c); e.Ev != EvAck || e.ID != id {
		t.Errorf("a tab: got %+v", e)
	}
	c.mu.Lock()
	_ = c.writeLocked(request{Op: "answer", ID: json.RawMessage(`"x"`)})
	_, _ = c.conn.Write([]byte("{not json\n"))
	c.mu.Unlock()
	if e := next(t, c); e.Ev != EvRefused || e.Code != "bad_request" || e.ID != "x" || !strings.Contains(e.Reason, "unknown op") {
		t.Errorf("got %+v", e)
	}
	if e := next(t, c); e.Ev != EvRefused || e.Code != "bad_request" || !strings.Contains(e.Reason, "bad request") {
		t.Errorf("got %+v", e)
	}
	if h.n.Load() != 1 {
		t.Errorf("the host took %d lines", h.n.Load())
	}
	id, _ = c.Send("ok")
	if e := next(t, c); e != (Event{Ev: EvAck, ID: id}) {
		t.Errorf("got %+v", e)
	}
}

// A client that does not read is dropped once its queue is full; the host
// publishing is never held up, and other clients keep getting everything.
func TestSlowClientDropped(t *testing.T) {
	var notes sync.Map
	l, h := serve(t, &Server{WriteTimeout: 50 * time.Millisecond, Notify: func(m string) { notes.Store(m, true) }})
	slow := l.dial(t) // never reads, not even the hello
	fast := l.client(t)
	var got sync.WaitGroup
	got.Add(1)
	var n atomic.Int64 // lines the fast client got
	go func() {
		defer got.Done()
		for e := range fast.Events() {
			if e.Ev == EvLog && n.Add(1) == 3*DefaultHubQueue {
				return
			}
		}
	}()
	var publishing time.Duration
	for i := range 3 * DefaultHubQueue {
		began := time.Now()
		h.Log("output", fmt.Sprint(i))
		publishing += time.Since(began)
		if i%DefaultHubQueue == 0 {
			// The fast client reads all of it, however slow the machine: the
			// lines until the next wait are as many as its queue holds.
			for wait := time.Now(); n.Load() <= int64(i) && time.Since(wait) < 5*time.Second; {
				time.Sleep(time.Millisecond)
			}
		}
	}
	if publishing > 2*time.Second {
		t.Errorf("publishing took %v", publishing)
	}
	got.Wait()
	if n := n.Load(); n != 3*DefaultHubQueue {
		t.Errorf("the fast client got %d lines", n)
	}
	_ = slow.SetReadDeadline(time.Now().Add(5 * time.Second))
	r := bufio.NewReader(slow)
	for {
		if _, err := r.ReadString('\n'); err != nil {
			break // dropped: the queued lines, if any, then the end
		}
	}
	if _, ok := notes.Load("client dropped: too slow"); !ok {
		t.Error("no drop was notified")
	}
}

// One client more than MaxClients is refused and hung up on; once one
// leaves there is room again.
func TestMaxClients(t *testing.T) {
	l, _ := serve(t, &Server{MaxClients: 2})
	a := l.client(t)
	l.client(t)
	extra := l.dial(t)
	defer extra.Close()
	var refusal Event
	if err := json.NewDecoder(extra).Decode(&refusal); err != nil || refusal.Ev != EvRefused || refusal.Code != "full" {
		t.Fatalf("full server: %+v (%v)", refusal, err)
	}
	if _, err := NewClient(l.dial(t)); err == nil || !strings.Contains(err.Error(), "too many clients") {
		t.Fatalf("a third client: %v", err)
	}
	a.Close()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		c, err := NewClient(l.dial(t))
		if err == nil {
			c.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no room after a client left: %v", err)
		}
	}
}

// A request line over MaxLine is refused, never given to the host, and the
// client is hung up on.
func TestOversizedLine(t *testing.T) {
	l, h := serve(t, &Server{MaxLine: 64})
	c := l.client(t)
	_, _ = c.Send(strings.Repeat("x", 30)) // fits
	nextOf(t, c, EvAck)
	go func() { _, _ = c.Send(strings.Repeat("y", 200)) }()
	if e := nextOf(t, c, EvRefused); e.Code != "bad_request" || e.Reason != "line too long" {
		t.Errorf("got %+v", e)
	}
	waitClosed(t, c)
	if h.n.Load() != 1 {
		t.Errorf("the host took %d lines", h.n.Load())
	}
}

// Clients submit concurrently while the host publishes; every line is acked
// once and reaches the host (run with -race).
func TestConcurrentSubmit(t *testing.T) {
	l, h := serve(t, &Server{})
	const clients, lines = 4, 50
	var wg sync.WaitGroup
	stop := make(chan struct{})
	go func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				h.Log("info", fmt.Sprint(i))
				h.State(i%2 == 0, false, "")
				time.Sleep(time.Millisecond)
			}
		}
	}()
	for range clients {
		c := l.client(t)
		wg.Add(1)
		go func() {
			defer wg.Done()
			want := map[string]bool{}
			for i := range lines {
				id, err := c.Send(fmt.Sprintf("line %d", i))
				if err != nil {
					t.Error(err)
					return
				}
				want[id] = true
			}
			for len(want) > 0 {
				select {
				case e, ok := <-c.Events():
					if !ok {
						t.Errorf("the connection ended: %v", c.Err())
						return
					}
					if e.Ev == EvAck {
						if !want[e.ID] {
							t.Errorf("unexpected ack %q", e.ID)
						}
						delete(want, e.ID)
					}
				case <-time.After(10 * time.Second):
					t.Error("acks missing")
					return
				}
			}
		}()
	}
	wg.Wait()
	close(stop)
	if got := h.n.Load(); got != clients*lines {
		t.Errorf("the host took %d lines, want %d", got, clients*lines)
	}
}

// When the context ends Serve hangs up on its clients and returns nil.
func TestServeEnds(t *testing.T) {
	l := newPipeListener()
	h := &fakeHost{Hub: NewHub(0)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- (&Server{}).Serve(ctx, l, h) }()
	c := l.client(t)
	cancel()
	waitClosed(t, c)
	if err := <-done; err != nil {
		t.Errorf("Serve: %v", err)
	}
}

// A client that sends nothing for IdleTimeout is dropped; pings keep it.
func TestIdleClientDropped(t *testing.T) {
	var notes sync.Map
	l, _ := serve(t, &Server{IdleTimeout: 150 * time.Millisecond, Notify: func(m string) { notes.Store(m, true) }})
	c := l.client(t)
	for range 4 {
		time.Sleep(75 * time.Millisecond)
		if err := c.Ping(); err != nil {
			t.Fatal(err)
		}
	}
	nextOf(t, c, EvPong)
	waitClosed(t, c)
	if _, ok := notes.Load("client dropped: idle"); !ok {
		t.Error("no idle drop was notified")
	}
}

func TestWireIDs(t *testing.T) {
	l, h := serve(t, &Server{})
	c := l.dial(t)
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	dec := json.NewDecoder(c)
	var hello Hello
	if err := dec.Decode(&hello); err != nil || hello.Protocol != "ntconsole.remote/v1" {
		t.Fatalf("hello %+v: %v", hello, err)
	}
	for _, id := range []string{`1`, `9007199254740993`, `-1.20e+09`, `""`, `"a<&\u0062"`, `true`, `null`, `[]`, `{}`} {
		for _, text := range []string{"ok", "no"} {
			if _, err := fmt.Fprintf(c, `{"op":"line","text":"%s","id":%s}`+"\n", text, id); err != nil {
				t.Fatal(err)
			}
			var got response
			if err := dec.Decode(&got); err != nil {
				t.Fatal(err)
			}
			want, code, echo := "ack", "", id
			switch id {
			case "true", "null", "[]", "{}":
				want, code, echo = "refused", "bad_request", ""
			default:
				if text == "no" {
					want, code = "refused", "busy"
				}
			}
			if got.Ev != want || got.Code != code || string(got.ID) != echo {
				t.Errorf("%s %s: %+v id=%s", text, id, got, got.ID)
			}
		}
	}
	if _, err := fmt.Fprintln(c, `{"op":"line","text":42,"id":1.0}`); err != nil {
		t.Fatal(err)
	}
	var bad response
	if err := dec.Decode(&bad); err != nil || string(bad.ID) != "1.0" || bad.Code != "bad_request" {
		t.Fatalf("malformed line: %+v, %v", bad, err)
	}
	if h.n.Load() != 5 {
		t.Errorf("submitted %d lines", h.n.Load())
	}
}
