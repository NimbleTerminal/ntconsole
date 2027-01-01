// Copyright (c) 2026 Neomantra Corp.

// Package remote lets another process on the same machine drive a console:
// send it lines, as if typed and entered, and read back what its log
// shows. A [Server] speaks the protocol over any [net.Listener] (a host
// should use a Unix socket in a private directory: the protocol has no
// authentication of its own) and hands the lines to a [Host], which the
// embedding program implements; a [Hub] fans the host's events out to the
// connected clients without ever blocking it. [Dial] is the client. A [Gate]
// says which lines the program lets another one run.
//
// The protocol is newline-delimited JSON, one object per line. The server
// speaks first, a hello: {"v":1,"app":"NAME","protocol":"ntconsole.remote/v1"} (or, when it has no room,
// {"ev":"refused","code":"full","reason":"..."} and it hangs up). Then the client sends
//
//	{"op":"line","text":"/load","id":"1"}  run one line
//	{"op":"ping"}                          answered {"ev":"pong"}
//
// and the server sends, in any order,
//
//	{"ev":"ack","id":"1"}                        the line was taken
//	{"ev":"refused","id":"1","code":"busy","reason":"..."}     it was not (or a request was bad)
//	{"ev":"log","kind":"output","text":"...","seq":7}   a line the log committed
//	{"ev":"state","busy":false,"asking":false,"note":"..."}  the host's state, on change
//
// An optional id is a JSON string or number, echoed verbatim on ack,
// refused or pong. Invalid ids are omitted. Refusals keep a human-readable
// reason and carry a stable code. bad_request means malformed input, an
// oversized line or unknown op, busy means the host declined the line,
// and full means the server has no room for another connection.
//
// A client that does not keep up is dropped. The server, the hub and the client
// are native only; for js/wasm and TinyGo the package has just the gate.
package remote
