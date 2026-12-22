// Copyright (c) 2026 Neomantra Corp.

//go:build !js && !tinygo

package remote

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"
)

// Client limits.
const (
	dialTimeout  = 5 * time.Second
	helloTimeout = 5 * time.Second
	// maxEventLine caps one line the server sends; a longer one ends the
	// connection.
	maxEventLine = 1 << 20
	// clientQueue is the events read and not yet taken from Events.
	clientQueue = 256
)

// Client is a connection to a [Server].
type Client struct {
	conn   net.Conn
	hello  Hello
	events chan Event
	closed chan struct{} // closed by Close
	once   sync.Once

	mu   sync.Mutex // writes and next
	next int

	errMu sync.Mutex
	err   error
}

// Dial connects to the server on the Unix socket at path and reads its
// hello.
func Dial(path string) (*Client, error) {
	conn, err := net.DialTimeout("unix", path, dialTimeout)
	if err != nil {
		return nil, err
	}
	return NewClient(conn)
}

// NewClient reads the server's hello from conn and returns a client over it.
// It closes conn when it fails. A server with no room answers with a
// refusal, which is the error.
func NewClient(conn net.Conn) (*Client, error) {
	r := bufio.NewReader(conn)
	_ = conn.SetReadDeadline(time.Now().Add(helloTimeout))
	line, err := readLine(r, maxEventLine)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("reading the hello: %w", err)
	}
	_ = conn.SetReadDeadline(time.Time{})
	var first struct {
		Hello
		Event
	}
	if err := json.Unmarshal(line, &first); err != nil {
		conn.Close()
		return nil, fmt.Errorf("reading the hello: %w", err)
	}
	if first.Ev == EvRefused {
		conn.Close()
		return nil, fmt.Errorf("refused: %s", first.Reason)
	}
	if first.V != Version {
		conn.Close()
		return nil, fmt.Errorf("protocol version %d, want %d", first.V, Version)
	}
	c := &Client{conn: conn, hello: first.Hello, events: make(chan Event, clientQueue), closed: make(chan struct{})}
	go c.read(r)
	return c, nil
}

// Hello is the server's hello.
func (c *Client) Hello() Hello { return c.hello }

// Events is what the server sends after its hello, in order. It is closed
// when the connection ends; Err then says why.
func (c *Client) Events() <-chan Event { return c.events }

// Err is why the connection ended: nil while it is open or after Close.
func (c *Client) Err() error {
	c.errMu.Lock()
	defer c.errMu.Unlock()
	return c.err
}

// read delivers the server's lines to Events until the connection ends.
func (c *Client) read(r *bufio.Reader) {
	defer close(c.events)
	for {
		line, err := readLine(r, maxEventLine)
		if err == nil {
			var e Event
			if err = json.Unmarshal(line, &e); err == nil {
				select {
				case c.events <- e:
					continue
				case <-c.closed:
					return
				}
			}
		}
		if !errors.Is(err, net.ErrClosed) {
			c.errMu.Lock()
			c.err = err
			c.errMu.Unlock()
		}
		return
	}
}

// Send asks the server to run line and returns the id its ack or refusal
// will carry.
func (c *Client) Send(line string) (id string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	id = strconv.Itoa(c.next)
	raw, _ := json.Marshal(id)
	return id, c.writeLocked(request{Op: opLine, Text: line, ID: raw})
}

// Ping asks the server for a pong.
func (c *Client) Ping() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writeLocked(request{Op: opPing})
}

func (c *Client) writeLocked(req request) error {
	b, err := json.Marshal(req)
	if err != nil {
		return err
	}
	_, err = c.conn.Write(append(b, '\n'))
	return err
}

// Close ends the connection; Events is closed once its reader stops.
func (c *Client) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.conn.Close()
}
