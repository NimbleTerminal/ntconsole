---
title: "Driving it from another process"
weight: 90
---

# Driving it from another process

Package `remote` lets another process on the same machine enter lines in a running console and follow its log: a test, a script, an editor plugin or an AI agent. It is native only, with nothing for `js/wasm` or TinyGo but the [gate](#choosing-what-it-may-run).

> **There is no authentication.** Whoever can open the socket can run any command. Put it in a directory only its owner can enter, and do not serve it over a network.

## Serving

The server runs on its own goroutines, and the console belongs to yours. So the host passes each line across, here as a Bubble Tea message:

```go
type remoteLine string

type remoteHost struct {
	program *tea.Program
	hub     *remote.Hub
}

func (h remoteHost) Submit(line string) error {
	h.program.Send(remoteLine(line))
	return nil // or an error, whose text the client is sent
}

func (h remoteHost) Subscribe() (<-chan remote.Event, func()) { return h.hub.Subscribe() }
```

A `Hub` sends events to every client. `FollowLog` feeds it the console's log:

```go
func serveRemote(ctx context.Context, p *tea.Program, con *ntconsole.Model, path string) error {
	l, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	hub := remote.NewHub(0)
	defer hub.FollowLog(con.Log)()
	server := &remote.Server{App: "game"}
	return server.Serve(ctx, l, remoteHost{p, hub})
}
```

Call that on a goroutine, and run each line when its message arrives in `Update`:

```go
case remoteLine:
	a.con.Run(string(msg))
```

`Run` marks the line `⇢` in the log, so a player can see that it was not typed.

A command can tell too. While a line from `Run` is running, `ctx.Remote()` is true, so a command that only the player should give can refuse it:

```go
con.Registry.Register(ntconsole.Command{
	Name:    "delete",
	Usage:   "delete NAME",
	Summary: "delete a saved game",
	Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
		if ctx.Remote() {
			return errors.New("only at the keyboard")
		}
		fmt.Fprintln(ctx.Out, "deleted", inv.Arg(0))
		return nil
	},
})
```

It answers for the line being run, so ask it in `Run` or `OnText` itself, not later from a function given to `ctx.Go`.

## Choosing what it may run

A `Gate` decides for all commands in one place, before a line runs. Each command that another process may run has a rule, and one without a rule is refused, so a command that you add later is closed until you open it:

```go
gate := &remote.Gate{Rules: map[string]remote.Rule{
	"speed":  remote.Allow,
	"delete": remote.RefuseWith("only at the keyboard"),
	"load": func(args []string) string {
		if len(args) > 1 {
			return "one level at a time"
		}
		return "" // it may run
	},
}}
```

Ask it right before `Run`, on the goroutine that owns the console:

```go
case remoteLine:
	if _, err := a.gate.Check(a.con, string(msg)); err != nil {
		a.con.Log.Add(ntconsole.KindError, err.Error())
		break
	}
	a.con.Run(string(msg))
```

The client reads the refusal in the log: `/delete is not taken remotely: only at the keyboard`. The gate judges the command that the console would run, so an alias or other spelling gets the same answer. Rules go by a command's name, not its aliases.

- The console must be in [slash mode]({{< relref "menu" >}}). Text without a slash is given to `OnText`, and passes.
- `Check` returns the command and its arguments too, also when it refuses them.
- `Limit` is called for each line that would pass, and its error refuses the line. Use it to take only so many a minute.
- A command that the console doesn't have is refused. Give `Unknown` a rule to change that.

While a [question]({{< relref "commands#asking-before-doing-it" >}}) shows, `Run` still runs lines. A line can ask a question too, but none can answer one. To refuse lines meanwhile, check `con.Asking()` before you call `Run`.

## Connecting

From Go:

```go
c, err := remote.Dial(path)
if err != nil {
	return err
}
defer c.Close()
if _, err := c.Send("/speed 20"); err != nil {
	return err
}
for ev := range c.Events() {
	if ev.Ev == remote.EvLog && ev.Kind == "output" {
		fmt.Fprintln(out, ev.Text)
		break
	}
}
```

From anything else, the protocol is one JSON object to a line. After the server's greeting, `<` is what a client sends and `>` what it gets back:

```
> {"v":1,"app":"game","protocol":"ntconsole.remote/v1"}
< {"op":"line","text":"/speed 20","id":"1"}
> {"ev":"ack","id":"1"}
> {"ev":"log","kind":"remote","text":"⇢ /speed 20","seq":1}
> {"ev":"log","kind":"output","text":"speed 20","seq":2}
```

An `ack` means the line was taken, not that it has run, so log lines can arrive before or after it. The `id` is optional and comes back as it was sent.

| The server sends | When |
| --- | --- |
| `ack` | a line was taken |
| `refused` | it was not. `reason` says why, and `code` is `bad_request`, `busy` (the host declined it) or `full` (too many clients) |
| `log` | the console logged a line. `seq` counts them |
| `state` | the host called `hub.State(busy, asking, note)` with something new |
| `pong` | the client sent `{"op":"ping"}` |

## Limits

By default a server takes 4 clients at once and lines of up to 16 KiB, and drops a client that sends nothing for 10 minutes; a ping counts. The fields of `remote.Server` change these. A client that does not keep up with the log is dropped too, so the game never waits for one. A line with a line break, control character or text-direction character in it is refused.

## Reporting state to a terminal

A program that is sometimes busy or waiting for an answer can also say so to the terminal it runs in. Keep a `teaconsole.Status{App: "game"}` and return `status.Update(busy, asking)` from Bubble Tea's `Update`. When the state changes it sends OSC 7501, which [ntrecord](https://nimbleterminal.github.io/ntrecord/) and other tools can wait on: `blocked` while a question waits, even during work, and otherwise `working` or `idle`.
