// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Ctx is what a command sees: the log's output and error writers, and the
// host's own value. Out and Err are for output written synchronously inside
// Run: the Model flushes them when a line is submitted, so a final line
// without a newline appears. Background work should use [Ctx.Go], which gets
// its own writer and flushes it when the function returns.
type Ctx struct {
	Out  io.Writer
	Err  io.Writer
	Host any

	// goFn is set by the Model to run background work with the log's
	// writer; when nil, Go falls back to a plain goroutine on Out.
	goFn func(func(io.Writer))
	// copyFn is set by the Model to take Copy requests.
	copyFn func(string)
	// askFn is set by the Model to take Ask's questions.
	askFn func(Question)
	// remote is set while Model.Run runs a line.
	remote bool
}

// Remote reports whether the line being run came from [Model.Run] and not from
// the prompt. It is for a command's Run and for OnText, while they run.
// Without a Model it is false. Do not call it from a function given to
// [Ctx.Go]: the line it would answer for is gone, and the call is a data race
// with Run.
func (c *Ctx) Remote() bool { return c != nil && c.remote }

// Copy asks the host to put text on the clipboard, as a mouse selection
// does (see Model.TakeCopy). Call it from a command's Run, on the UI
// goroutine. Without a Model it does nothing.
func (c *Ctx) Copy(text string) {
	if c != nil && c.copyFn != nil {
		c.copyFn(text)
	}
}

// Ask is [Model.Ask], for a command's Run: it asks q, after any questions
// already waiting, and returns at once. What is to happen after the answer goes
// in q.Done, which may still write to Out and Err. Without a Model nobody can
// answer, and Done is called with "" at once, its error ignored. Call Ask on the
// UI goroutine, not from a function given to [Ctx.Go].
func (c *Ctx) Ask(q Question) {
	if c != nil && c.askFn != nil {
		c.askFn(q)
		return
	}
	if q.Done != nil && (q.Live == nil || q.Live()) {
		_ = q.Done("")
	}
}

// Go runs fn in the background. fn writes to out, which is the log's
// goroutine-safe writer when the Model wired one, else Ctx.Out.
func (c *Ctx) Go(fn func(out io.Writer)) {
	if c.goFn != nil {
		c.goFn(fn)
		return
	}
	out := c.Out
	if out == nil {
		out = io.Discard
	}
	go fn(out)
}

func (c *Ctx) out() io.Writer {
	if c == nil || c.Out == nil {
		return io.Discard
	}
	return c.Out
}

// Candidate is one completion choice. Text is what gets inserted, Display
// is shown in the menu (Text when empty), and Note is an optional gloss.
// A command gives a value with spaces or quotes in it plainly, as "New Folder":
// [Registry.Complete] quotes it, so that it is one argument once inserted.
// Example marks a sample of what the argument looks like rather than a word
// the command takes: it is drawn muted, and the slash argument popup never
// highlights it by default, so enter runs the line as typed instead of
// replacing the word with the example. Tab and up/down still reach it.
type Candidate struct {
	Text, Display, Note string
	Example             bool
}

// Command is one entry in a [Registry].
type Command struct {
	Name    string
	Aliases []string
	Usage   string // "load NAME"
	Summary string // one line, shown by help
	Help    string // long text, shown by "help NAME"
	Group   string

	// RawArgs marks a command that takes free text, such as "say TEXT":
	// quotes and backslashes in its arguments are ordinary characters, so an
	// apostrophe is not an open quote. Invocation.ArgLine is the text as
	// typed and Invocation.Args its words.
	RawArgs bool

	// Disabled, when set, returns a non-empty reason while the command is
	// unavailable.
	Disabled func() string

	// Complete returns argument candidates. args holds the completed
	// arguments before the one being typed; partial is that argument so far.
	Complete func(args []string, partial string) []Candidate

	Run func(ctx *Ctx, inv Invocation) error
}

// blanks are the characters that end a word.
const blanks = " \t\r\n"

// cutCommand cuts line after its first word, the command's, dropping the
// blanks before it.
func cutCommand(line string) (word, rest string) {
	line = strings.TrimLeft(line, blanks)
	if i := strings.IndexAny(line, blanks); i >= 0 {
		return line[:i], line[i:]
	}
	return line, ""
}

// split breaks the text after the command word into arguments: by [Split],
// or at whitespace alone for a RawArgs command.
func (c *Command) split(argLine string) ([]string, error) {
	if c.RawArgs {
		return strings.Fields(argLine), nil
	}
	return Split(argLine)
}

// Registry is the command table.
type Registry struct {
	// OnClear is called by the built-in clear command.
	OnClear func()

	cmds  []*Command
	index map[string]*Command // lowercase name or alias to command
}

// NewRegistry returns a registry holding the built-in help and clear.
func NewRegistry() *Registry {
	r := &Registry{index: map[string]*Command{}}
	_ = r.Register(Command{
		Name:    "help",
		Usage:   "help [COMMAND]",
		Summary: "list commands, or describe one",
		Group:   "console",
		Run:     r.runHelp,
	})
	_ = r.Register(Command{
		Name:    "clear",
		Usage:   "clear",
		Summary: "clear the log",
		Group:   "console",
		Run: func(*Ctx, Invocation) error {
			if r.OnClear != nil {
				r.OnClear()
			}
			return nil
		},
	})
	return r
}

// Register adds c. It fails on an empty name or a name that contains
// whitespace, on a nil Run, and when the name or any alias matches (ignoring case) a name
// or alias already registered, including c's own.
func (r *Registry) Register(c Command) error {
	names := append([]string{c.Name}, c.Aliases...)
	seen := map[string]bool{}
	for _, n := range names {
		if n == "" || strings.ContainsAny(n, " \t\r\n") {
			return errors.New("invalid command name " + quote(n))
		}
		key := strings.ToLower(n)
		if seen[key] || r.index[key] != nil {
			return errors.New("duplicate command name " + quote(n))
		}
		seen[key] = true
	}
	if c.Run == nil {
		return errors.New("command " + quote(c.Name) + " has no Run")
	}
	cp := c
	cp.Aliases = append([]string(nil), c.Aliases...)
	r.cmds = append(r.cmds, &cp)
	for key := range seen {
		r.index[key] = &cp
	}
	return nil
}

// Lookup finds a command by name or alias, ignoring case.
func (r *Registry) Lookup(name string) (*Command, bool) {
	c, ok := r.index[strings.ToLower(name)]
	return c, ok
}

// Commands returns every command sorted by Group, then Name.
func (r *Registry) Commands() []*Command {
	out := append([]*Command(nil), r.cmds...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Parse finds the command that line runs, and its arguments, and runs nothing.
// It is for a program that judges a line before it runs: what it returns is what
// [Registry.Dispatch] would run. line carries no slash prefix.
//
// A blank line gives a nil command and no error. An unknown command gives a nil
// command, an Invocation with the unknown name in lower case, Raw and ArgLine, and
// the error that Dispatch returns. Arguments that cannot be split, as
// with an open quote, give the command, an Invocation with its Name, Raw and
// ArgLine, and the error. Parse does not look at [Command.Disabled].
func (r *Registry) Parse(line string) (*Command, Invocation, error) {
	raw := strings.TrimSpace(line)
	if raw == "" {
		return nil, Invocation{}, nil
	}
	word, argLine := cutCommand(raw)
	argLine = strings.TrimSpace(argLine)
	c, ok := r.Lookup(word)
	if !ok {
		return nil, Invocation{Name: strings.ToLower(word), Raw: raw, ArgLine: argLine}, unknownCommand(word)
	}
	inv := Invocation{Name: c.Name, Raw: raw, ArgLine: argLine}
	args, err := c.split(argLine)
	if err != nil {
		return c, inv, err
	}
	inv.Args = args
	return c, inv, nil
}

// Dispatch runs one line, which carries no slash prefix. A blank line does
// nothing. An unknown command, a disabled command, a bad quote (but for a
// RawArgs command) and a command's own error all come back as errors.
func (r *Registry) Dispatch(ctx *Ctx, line string) error {
	c, inv, err := r.Parse(line)
	if c == nil {
		return err
	}
	if c.Disabled != nil {
		if reason := c.Disabled(); reason != "" {
			return errors.New(c.Name + " is unavailable: " + reason)
		}
	}
	if err != nil {
		return err
	}
	return c.Run(ctx, inv)
}

func (r *Registry) runHelp(ctx *Ctx, inv Invocation) error {
	w := ctx.out()
	if len(inv.Args) > 0 {
		c, ok := r.Lookup(inv.Args[0])
		if !ok {
			return unknownCommand(inv.Args[0])
		}
		usage := c.Usage
		if usage == "" {
			usage = c.Name
		}
		var b strings.Builder
		b.WriteString(usage + "\n")
		if len(c.Aliases) > 0 {
			b.WriteString("aliases: " + strings.Join(c.Aliases, ", ") + "\n")
		}
		if c.Help != "" {
			b.WriteString(c.Help + "\n")
		} else if c.Summary != "" {
			b.WriteString(c.Summary + "\n")
		}
		_, err := io.WriteString(w, b.String())
		return err
	}

	cmds := r.Commands()
	width := 0
	for _, c := range cmds {
		if len(c.Name) > width {
			width = len(c.Name)
		}
	}
	var b strings.Builder
	for i, c := range cmds {
		if c.Group != "" && (i == 0 || cmds[i-1].Group != c.Group) {
			b.WriteString(c.Group + ":\n")
		}
		b.WriteString(c.Name + strings.Repeat(" ", width-len(c.Name)) + "  " + c.Summary)
		if c.Disabled != nil {
			if reason := c.Disabled(); reason != "" {
				b.WriteString(" (unavailable: " + reason + ")")
			}
		}
		b.WriteString("\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// unknownCommand is the one place the unknown-command error is made.
func unknownCommand(name string) error { return &unknownCommandError{name: name} }

// unknownCommandError names a command the registry lacks and points at help.
// Its Error has no slash prefix, like the lines Dispatch takes; a slash-mode
// [Model] logs hint("/") instead.
type unknownCommandError struct{ name string }

func (e *unknownCommandError) Error() string { return e.hint("") }

// hint is the message with prefix before help.
func (e *unknownCommandError) hint(prefix string) string {
	return "unknown command " + quote(e.name) + " — try " + prefix + "help"
}

func quote(s string) string { return strconv.Quote(s) }
