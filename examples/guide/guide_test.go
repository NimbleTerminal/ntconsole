// Copyright (c) 2026 Neomantra Corp.

//go:build !js

package guide

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/remote"
	"nimbleterminal.dev/ntconsole/teaconsole"
	"nimbleterminal.dev/ntconsole/tinyconsole"
)

// gameWorld stands for the program the console is in.
type gameWorld struct {
	speed  int
	paused bool
	said   string
}

func (w *gameWorld) say(s string)        { w.said = s }
func (w *gameWorld) delete(string) error { return nil }
func (w *gameWorld) snapshot() []string  { return []string{"north", "south"} }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newConsole(t *testing.T, world *gameWorld) *ntconsole.Model {
	t.Helper()
	con, _ := ntconsole.New(ntconsole.Options{Prompt: "> ", Slash: true})
	con.Registry.Register(ntconsole.Command{
		Name:    "greet",
		Usage:   "greet NAME",
		Summary: "say hello",
		Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
			fmt.Fprintf(ctx.Out, "hello, %s\n", inv.Arg(0))
			return nil
		},
	})
	con.OnText = func(ctx *ntconsole.Ctx, text string) {
		fmt.Fprintln(ctx.Out, "you said:", text)
	}
	must(t, registerSpeed(con, world))
	return con
}

func registerSpeed(con *ntconsole.Model, world *gameWorld) error {
	err := con.Registry.Register(ntconsole.Command{
		Name:    "speed",
		Aliases: []string{"sp"},
		Usage:   "speed [STEPS]",
		Summary: "steps a second, 1 to 30",
		Group:   "game",
		Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
			if len(inv.Args) > 0 {
				n, err := inv.Int(0)
				if err != nil {
					return err
				}
				if n < 1 || n > 30 {
					return fmt.Errorf("speed is 1 to 30, not %d", n)
				}
				world.speed = n
			}
			fmt.Fprintln(ctx.Out, "speed", world.speed)
			return nil
		},
	})
	return err
}

func typeText(con *ntconsole.Model, s string) {
	for _, r := range s {
		con.Update(ntconsole.Key{Code: r, Text: string(r)})
	}
}

func enter(con *ntconsole.Model, lines ...string) {
	for _, l := range lines {
		con.Editor.SetValue(l)
		con.Update(ntconsole.Key{Code: ntconsole.KeyEsc}) // no menu in the way
		con.Update(ntconsole.Key{Code: ntconsole.KeyEnter})
	}
}

func transcript(con *ntconsole.Model) string {
	var b strings.Builder
	for _, e := range con.Log.Entries() {
		b.WriteString(e.Text + "\n")
	}
	return b.String()
}

func wantLast(t *testing.T, con *ntconsole.Model, kind ntconsole.Kind, text string) {
	t.Helper()
	es := con.Log.Entries()
	if len(es) == 0 || es[len(es)-1].Kind != kind || es[len(es)-1].Text != text {
		t.Errorf("last log line is not %s %q in:\n%s", kind, text, transcript(con))
	}
}

func TestGettingStarted(t *testing.T) {
	con := newConsole(t, &gameWorld{})
	enter(con, "/greet world", "just text")
	wantPage(t, "getting-started", "```\n"+transcript(con)+"```")
}

func TestCommands(t *testing.T) {
	world := &gameWorld{speed: 8}
	con := newConsole(t, world)
	enter(con, "/speed 20", "/sp", "/speed 99", "/sped")
	wantPage(t, "commands", "```\n"+transcript(con)+"```")

	for typed, want := range map[string][]string{
		`Open`: {"Open"}, `"Two Rooms"`: {"Two Rooms"}, `Two\ Rooms`: {"Two Rooms"}, `Two Rooms`: {"Two", "Rooms"},
	} {
		if got, err := ntconsole.Split(typed); err != nil || !slices.Equal(got, want) {
			t.Errorf("Split(%s) = %q, %v", typed, got, err)
		}
	}
	enter(con, "/speed fast")
	wantLast(t, con, ntconsole.KindError, `argument 0: not an integer: "fast"`) // limits.md, too

	err := con.Registry.Register(ntconsole.Command{
		Name:    "say",
		Usage:   "say TEXT",
		Summary: "say something to everyone",
		RawArgs: true,
		Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
			world.say(inv.ArgLine)
			return nil
		},
	})
	must(t, err)
	enter(con, "/say don't panic")
	if world.said != "don't panic" {
		t.Errorf("said %q", world.said)
	}
	enter(con, "/greet don't")
	if es := con.Log.Entries(); es[len(es)-1].Kind != ntconsole.KindError {
		t.Error("an apostrophe without RawArgs is not an error")
	}

	must(t, con.Registry.Register(ntconsole.Command{
		Name: "level",
		Run:  func(*ntconsole.Ctx, ntconsole.Invocation) error { return nil },
		Complete: func(args []string, partial string) []ntconsole.Candidate {
			if len(args) > 0 {
				return nil // only the first argument has values to offer
			}
			return []ntconsole.Candidate{
				{Text: "Open", Note: "no walls"},
				{Text: "Two Rooms", Note: "a wall with two doors"},
			}
		},
	}))
	typeText(con, "/level tw")
	con.Update(ntconsole.Key{Code: ntconsole.KeyTab})
	if got := con.Editor.Value(); got != `/level "Two Rooms" ` {
		t.Errorf("completed to %q", got)
	}

	must(t, con.Registry.Register(ntconsole.Command{
		Name: "resume",
		Run:  func(*ntconsole.Ctx, ntconsole.Invocation) error { return nil },
		Disabled: func() string {
			if !world.paused {
				return "the game is not paused"
			}
			return ""
		},
	}))
	enter(con, "/resume")
	wantLast(t, con, ntconsole.KindError, "resume is unavailable: the game is not paused")
	wantPage(t, "commands", "`resume is unavailable: the game is not paused`")
	enter(con, "/help")
	if !strings.Contains(transcript(con), "(unavailable: the game is not paused)") {
		t.Error("help does not give the reason")
	}

	enter(con, "/help speed")
	if got := transcript(con); !strings.HasSuffix(got, "speed [STEPS]\naliases: sp\nsteps a second, 1 to 30\n") {
		t.Errorf("help speed:\n%s", got)
	}

	con.Editor.SetValue("half typed")
	con.Run("/speed 20")
	es := con.Log.Entries()
	if e := es[len(es)-2]; e.Kind != ntconsole.KindRemote || e.Text != "⇢ /speed 20" {
		t.Errorf("Run echoed %+v", e)
	}
	if con.Editor.Value() != "half typed" || slices.Contains(con.History.Entries(), "/speed 20 ") {
		t.Error("Run disturbed the prompt")
	}
}

func TestAsk(t *testing.T) {
	world, now := &gameWorld{}, time.Unix(0, 0)
	con, err := ntconsole.New(ntconsole.Options{Prompt: "> ", Slash: true, Now: func() time.Time { return now }})
	must(t, err)
	must(t, con.Registry.Register(ntconsole.Command{
		Name: "delete",
		Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
			name := inv.Arg(0)
			ctx.Ask(ntconsole.Question{
				Text: fmt.Sprintf("Delete the level %q?", name),
				Done: func(answer string) error {
					if answer != "yes" {
						return nil
					}
					if err := world.delete(name); err != nil {
						return err
					}
					fmt.Fprintln(ctx.Out, "deleted", name)
					return nil
				},
			})
			return nil
		},
	}))
	enter(con, `/delete "Two Rooms"`)
	typeText(con, "y") // before it is drawn, and without a size: not an answer
	wantPage(t, "limits", "Until the console knows its size, only ctrl+c does anything")

	g := &player{con: con}
	if g.showQuestion(); !g.open {
		t.Error("the console was not opened for the question")
	}
	con.SetSize(60, 3, nil)
	var shown strings.Builder
	for _, l := range ntconsole.Layout(con.Screen(), 60, 3) {
		shown.WriteString(strings.TrimRight(l.Text(), " ") + "\n")
	}
	wantPage(t, "commands", "```\n"+shown.String()+"```")
	now = now.Add(400 * time.Millisecond)
	typeText(con, "y")
	wantLast(t, con, ntconsole.KindOutput, "deleted Two Rooms")
	wantPage(t, "commands", "```\n"+transcript(con)+"```")

	hub := remote.NewHub(0)
	events, stop := hub.Subscribe()
	defer stop()
	con.Ask(ntconsole.Question{Text: "Again?"})
	reportState(con, hub, &teaconsole.Status{App: "game"}, false)
	select {
	case ev := <-events:
		if ev.Ev != remote.EvState || !ev.Asking {
			t.Errorf("the hub sent %+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Error("the hub sent nothing")
	}
}

func (g *player) showQuestion() {
	if _, asking := g.con.Asking(); asking {
		g.show(true)
	}
}

// asker is a Bubble Tea program that asks questions.
type asker struct{ con *ntconsole.Model }

func (a asker) View() tea.View {
	v := tea.NewView(ntconsole.RenderTerm(a.con.Screen(), 40, 8, ntconsole.DefaultTermTheme()))
	_, asking := a.con.Asking()
	v.KeyboardEnhancements = tea.KeyboardEnhancements{
		ReportEventTypes:           true,
		ReportAllKeysAsEscapeCodes: asking, // a letter's repeats need this one
		ReportAssociatedText:       asking, // and with it, this one
	}
	return v
}

// While it asks, the terminal is to report the repeats of every key, and after
// that still those of ctrl+c.
func TestAskForRepeats(t *testing.T) {
	con := newConsole(t, &gameWorld{})
	con.SetSize(40, 8, nil)
	a := asker{con}
	want := tea.KeyboardEnhancements{ReportEventTypes: true}
	if got := a.View().KeyboardEnhancements; got != want {
		t.Errorf("before the question: %+v", got)
	}
	con.Ask(ntconsole.Question{Text: "Sure?"})
	want.ReportAllKeysAsEscapeCodes, want.ReportAssociatedText = true, true
	if got := a.View().KeyboardEnhancements; got != want {
		t.Errorf("while it shows: %+v", got)
	}
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	if !con.Update(teaconsole.KeyFrom(ctrlC)) {
		t.Error("ctrl+c did not dismiss it")
	}
	want.ReportAllKeysAsEscapeCodes, want.ReportAssociatedText = false, false
	if got := a.View().KeyboardEnhancements; got != want {
		t.Errorf("after it: %+v", got)
	}
	if ctrlC.IsRepeat = true; !con.Update(teaconsole.KeyFrom(ctrlC)) {
		t.Error("a repeat of the ctrl+c that dismissed it would quit the program")
	}
}

func reportState(con *ntconsole.Model, hub *remote.Hub, status *teaconsole.Status, busy bool) tea.Cmd {
	_, asking := con.Asking()
	hub.State(busy, asking, "")
	return status.Update(busy, asking)
}

func TestMenu(t *testing.T) {
	world := &gameWorld{speed: 8}
	con := newConsole(t, world)
	typeText(con, "/speed ")
	if !con.Busy() {
		t.Error("Busy is false with the menu open")
	}
	con.Update(ntconsole.Key{Code: ntconsole.KeyEnter})
	wantLast(t, con, ntconsole.KindOutput, "speed 8") // ran, and changed nothing

	typeText(con, "/gr")
	con.Update(ntconsole.Key{Code: ntconsole.KeyEnter})
	if got := con.Editor.Value(); got != "/greet " {
		t.Errorf("enter on part of a name gave %q", got)
	}
}

func save(region string) error { return nil }

func TestOutput(t *testing.T) {
	world := &gameWorld{}
	con := newConsole(t, world)
	con.Log.Add(ntconsole.KindInfo, "a door opens somewhere")
	wantLast(t, con, ntconsole.KindInfo, "a door opens somewhere")

	logger := slog.New(slog.NewTextHandler(con.Log.Writer(ntconsole.KindInfo), nil))
	logger.Info("loaded", "level", "Open")
	if got := transcript(con); !strings.Contains(got, `level=INFO msg=loaded level=Open`) {
		t.Errorf("slog wrote %q", got)
	}

	must(t, con.Registry.Register(ntconsole.Command{
		Name: "save",
		Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
			regions := world.snapshot() // copied here, while it is safe to read the world
			ctx.Go(func(out io.Writer) {
				fmt.Fprint(out, "saving")
				for _, r := range regions {
					if err := save(r); err != nil {
						fmt.Fprintln(out, " failed:", err)
						return
					}
					fmt.Fprint(out, ".")
				}
				fmt.Fprintln(out, " done")
			})
			return nil
		},
	}))
	done := make(chan bool, 1)
	stop := con.Log.Observe(func(e ntconsole.Entry) {
		if strings.HasSuffix(e.Text, "done") {
			done <- true
		}
	})
	defer stop()
	enter(con, "/save")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the save did not finish")
	}
	wantLast(t, con, ntconsole.KindOutput, "saving.. done")
	wantPage(t, "output", "`saving.. done`")

	w := con.Log.Writer(ntconsole.KindOutput)
	fmt.Fprint(w, "half a line")
	if ls, _ := con.Log.Lines(); ls[len(ls)-1].Text() != "half a line" {
		t.Error("an unfinished line does not show")
	}
	con.Log.Add(ntconsole.KindOutput, "\x1b[31mred\x1b[0m\r50%")
	wantLast(t, con, ntconsole.KindOutput, "red50%") // limits.md
}

// player is a program that opens and closes a console.
type player struct {
	con    *ntconsole.Model
	open   bool
	played string

	width, height int // of the screen, whose top half has the console
	frame         *ntconsole.Frame
}

func (g *player) play(k ntconsole.Key) { g.played += k.String() }

func (g *player) key(k ntconsole.Key) {
	if g.open {
		if !g.con.Update(k) && k.String() == "`" {
			g.show(false)
		}
		return
	}
	if k.String() == "`" {
		g.show(true)
		return
	}
	g.play(k)
}

func (g *player) esc(k ntconsole.Key) {
	if k.String() == "esc" && !g.con.Busy() {
		g.show(false)
		return
	}
	g.con.Update(k)
}

func (g *player) size() {
	if g.open {
		g.con.SetSize(g.width, g.height/2, g.frame) // the same numbers you draw it with
	} else {
		g.con.SetSize(0, 0, nil)
	}
}

func (g *player) show(open bool) {
	g.open = open
	g.size()
}

// fit is size for a program that draws the console from row top on, in rows
// rows, however small the terminal is.
func (g *player) fit(top, rows, width, height int, frame *ntconsole.Frame) {
	if top+rows > height { // the terminal cuts off its end
		g.con.SetSize(0, 0, nil)
	} else {
		g.con.SetSize(width, rows, frame)
	}
}

// Without a size a question can't be read to its end, but one that was before can
// still be answered.
func TestQuestionReadBefore(t *testing.T) {
	for _, read := range []bool{false, true} {
		now := time.Unix(0, 0)
		con, err := ntconsole.New(ntconsole.Options{Prompt: "> ", Now: func() time.Time { return now }})
		must(t, err)
		answer := "none"
		con.Ask(ntconsole.Question{Text: "Sure?", Done: func(a string) error { answer = a; return nil }})
		if read {
			con.SetSize(40, 8, nil)
			ntconsole.Layout(con.Screen(), 40, 8)
		}
		con.SetSize(0, 0, nil)
		ntconsole.Layout(con.Screen(), 40, 8)
		now = now.Add(time.Second)
		con.Update(ntconsole.Key{Code: 'y', Text: "y"})
		if want := map[bool]string{false: "none", true: "yes"}[read]; answer != want {
			t.Errorf("read before: %v, and the answer to y is %q, want %q", read, answer, want)
		}
	}
}

// A question left open in a console that is closed is not answered by the first
// key typed as it opens, or by any other in a line.
func TestQuestionInAHiddenConsole(t *testing.T) {
	now := time.Unix(0, 0)
	con, err := ntconsole.New(ntconsole.Options{
		Prompt:   "> ",
		Reserved: ntconsole.Actions{{ID: "console", Keys: []string{"`"}}},
		Now:      func() time.Time { return now },
	})
	must(t, err)
	g := &player{con: con, width: 40, height: 16}
	answer := "none"
	con.Ask(ntconsole.Question{Text: "Sure?", Done: func(a string) error { answer = a; return nil }})
	g.showQuestion()
	press := func(after time.Duration, s string) {
		for _, r := range s {
			now = now.Add(after)
			g.key(ntconsole.Key{Code: r, Text: string(r)})
			if g.open {
				ntconsole.Layout(con.Screen(), g.width, g.height/2)
			}
		}
	}
	ntconsole.Layout(con.Screen(), g.width, g.height/2)
	press(time.Second, "`wasd")
	now = now.Add(10 * time.Minute)
	if press(80*time.Millisecond, "`yes"); g.played != "wasd" || answer != "none" {
		t.Errorf("played %q, and the answer is %q", g.played, answer)
	}
	if press(time.Second, "y"); answer != "yes" {
		t.Errorf("after a pause the answer to y is %q", answer)
	}
}

// A question whose end the terminal cut off takes no answer.
func TestCutOffQuestion(t *testing.T) {
	now := time.Unix(0, 0)
	con, err := ntconsole.New(ntconsole.Options{Prompt: "> ", Now: func() time.Time { return now }})
	must(t, err)
	g := &player{con: con, open: true}
	answer := "none"
	con.Ask(ntconsole.Question{Text: "Sure?", Done: func(a string) error { answer = a; return nil }})
	const top, rows, width = 2, 8, 40
	for _, tc := range []struct {
		height int
		want   string
	}{{top + rows - 1, "none"}, {top + rows, "yes"}} {
		g.fit(top, rows, width, tc.height, nil)
		ntconsole.Layout(con.Screen(), width, rows)
		now = now.Add(time.Second)
		if con.Update(ntconsole.Key{Code: 'y', Text: "y"}); answer != tc.want {
			t.Errorf("in a terminal of %d rows the answer to y is %q, want %q", tc.height, answer, tc.want)
		}
		now = now.Add(time.Second)
	}
}

func (g *player) mouse(msg tea.MouseMsg, x, y, w, h int, frame *ntconsole.Frame) {
	if ev, ok := teaconsole.MouseFrom(msg, x, y); ok && g.open {
		g.con.Mouse(ev, g.con.Screen(), w, h, frame)
	}
}

type fakeClipboard struct{ text string }

func (c *fakeClipboard) Write(s string) { c.text = s }

func TestHosting(t *testing.T) {
	con, err := ntconsole.New(ntconsole.Options{
		Prompt:   "> ",
		Slash:    true,
		Reserved: ntconsole.Actions{{ID: "console", Keys: []string{"`"}}},
	})
	must(t, err)
	g := &player{con: con}
	for _, r := range "w`ab`d" {
		g.key(ntconsole.Key{Code: r, Text: string(r)})
	}
	if g.played != "wd" || con.Editor.Value() != "ab" || g.open {
		t.Errorf("played %q, typed %q, open %v", g.played, con.Editor.Value(), g.open)
	}

	con.Editor.Reset()
	g.open = true
	typeText(con, "/")
	esc := ntconsole.Key{Code: ntconsole.KeyEsc}
	if g.esc(esc); !g.open {
		t.Error("esc closed the console before its menu")
	}
	if g.esc(esc); g.open {
		t.Error("the second esc did not close the console")
	}

	ctrlC := ntconsole.Key{Code: 'c', Mod: ntconsole.ModCtrl}
	if !con.Update(ctrlC) || con.Editor.Value() != "" {
		t.Error("ctrl+c did not clear the line")
	}
	if con.Update(ctrlC) {
		t.Error("ctrl+c on an empty line was not returned")
	}

	frame := &ntconsole.Frame{Title: "console"}
	const x, y, w, h = 3, 2, 40, 10
	g.width, g.height, g.frame = w, 2*h, frame
	g.show(true)
	con.Log.Add(ntconsole.KindOutput, "see maps/hall-2.txt for it")
	at := strings.Index("see maps/hall-2.txt", "maps") + 1 + x // past the frame
	row := y + h - 3                                           // above the prompt and the frame
	for range 2 {
		g.mouse(tea.MouseClickMsg{X: at, Y: row, Button: tea.MouseLeft}, x, y, w, h, frame)
		g.mouse(tea.MouseReleaseMsg{X: at, Y: row, Button: tea.MouseLeft}, x, y, w, h, frame)
	}
	clipboard := &fakeClipboard{}
	if text, ok := con.TakeCopy(); ok {
		clipboard.Write(text)
	}
	if clipboard.text != "maps/hall-2.txt" {
		t.Errorf("a double click copied %q", clipboard.text)
	}
	wantPage(t, "keys", "`maps/hall-2.txt`")

	con.ClearSelection()
	con.Update(ntconsole.Key{Code: 'a', Text: "a"})
	con.Update(ntconsole.Key{Code: 'a', Text: "a", Repeat: true}) // still held down
	con.Update(ntconsole.Key{Code: ntconsole.KeyBackspace})
	con.Update(ntconsole.Key{Code: 'u', Mod: ntconsole.ModCtrl})
	con.Update(ntconsole.Key{Text: "pasted text", Paste: true})
	if got := con.Editor.Value(); got != "pasted text" {
		t.Errorf("typed %q", got)
	}
}

func TestDrawing(t *testing.T) {
	con := newConsole(t, &gameWorld{})
	con.Log.Add(ntconsole.KindOutput, "drawn")
	frame := &ntconsole.Frame{Title: "console"}
	const w, h, rows = 40, 12, 6
	view := slices.Repeat([]string{"game"}, h)
	{
		screen := ntconsole.RenderTermFramed(con.Screen(), w, rows, ntconsole.DefaultTermTheme(), frame)
		copy(view, strings.Split(screen, "\n"))
	}
	if !strings.Contains(view[rows-3], "drawn") || view[rows] != "game" {
		t.Errorf("view:\n%s", strings.Join(view, "\n"))
	}
	if iw, ih := frame.Inner(9, 5); iw != 9 || ih != 5 {
		t.Error("a frame is drawn under 10 columns")
	}
	if iw, ih := frame.Inner(10, 5); iw != 8 || ih != 3 {
		t.Error("no frame at 10 by 5")
	}

	theme := ntconsole.DefaultTermTheme()
	theme[ntconsole.RolePrompt] = ntconsole.Style{Bold: true, FG: ntconsole.Color{Set: true, ANSI256: 214}}
	if got := ntconsole.RenderTerm(con.Screen(), w, 1, theme); !strings.Contains(got, "214") {
		t.Errorf("the prompt is not in color 214: %q", got)
	}

	cells := map[image.Point]string{}
	colors := map[ntconsole.Role]color.Color{}
	drawText := func(x, y int, s string, _ color.Color) { cells[image.Pt(x, y)] = s }
	for y, row := range ntconsole.LayoutFramed(con.Screen(), w, h, frame) {
		x := 0
		for _, span := range row {
			drawText(x, y, span.Text, colors[span.Role])
			x += ansi.StringWidth(span.Text)
		}
	}
	if got := cells[image.Pt(1, h-3)]; !strings.HasPrefix(got, "drawn") {
		t.Errorf("own renderer drew %q there", got)
	}
}

func TestDrawingOnAnImage(t *testing.T) {
	con := newConsole(t, &gameWorld{})
	frame := &ntconsole.Frame{Title: "console"}
	const scale = 2
	img := image.NewRGBA(image.Rect(0, 0, 480, 360))
	white := color.RGBA{255, 255, 255, 255}
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	top := image.Rect(0, 0, img.Rect.Dx(), img.Rect.Dy()/2)
	con.SetSize(top.Dx()/(6*scale), top.Dy()/(9*scale), frame)
	err := tinyconsole.DrawFramed(img, top, con.Screen(), scale, 200, frame)
	must(t, err)
	if img.RGBAAt(100, 60) == white || img.RGBAAt(100, 200) != white {
		t.Error("the console does not cover exactly the top half")
	}
	if cw, ch := tinyconsole.Tiny5Mono().Size(); cw != 6 || ch != 9 {
		t.Errorf("the font's cell is %d by %d", cw, ch)
	}
}

func TestHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")
	open := func() *ntconsole.Model {
		con, err := ntconsole.New(ntconsole.Options{
			Prompt:     "> ",
			Slash:      true,
			Store:      ntconsole.NewFileStore(path, 500),
			HistoryMax: 500,
		})
		must(t, err)
		return con
	}
	enter(open(), "/speed 9", "hello")
	con := open()
	con.Editor.SetValue("/sp")
	con.Update(ntconsole.Key{Code: ntconsole.KeyEsc})
	con.Update(ntconsole.Key{Code: ntconsole.KeyUp})
	if got := con.Editor.Value(); got != "/speed 9" {
		t.Errorf("up after /sp gave %q", got)
	}

	con.Editor.KeyMap.DeleteWordBack = ntconsole.Binding{"ctrl+w", "alt+backspace"}
	con.Update(ntconsole.Key{Code: ntconsole.KeyBackspace, Mod: ntconsole.ModAlt})
	if got := con.Editor.Value(); got != "/speed " {
		t.Errorf("alt+backspace left %q", got)
	}
}

func registerDelete(con *ntconsole.Model) {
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
}

func TestRemoteRefused(t *testing.T) {
	con := newConsole(t, &gameWorld{})
	registerDelete(con)
	enter(con, "/delete north")
	wantLast(t, con, ntconsole.KindOutput, "deleted north")
	con.Run("/delete south")
	wantLast(t, con, ntconsole.KindError, "only at the keyboard")
}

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

// newGate has the rules of the commands that another process may run.
func newGate() *remote.Gate {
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
	return gate
}

type gatedApp struct {
	remoteApp
	gate *remote.Gate
}

func (a gatedApp) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case remoteLine:
		if _, err := a.gate.Check(a.con, string(msg)); err != nil {
			a.con.Log.Add(ntconsole.KindError, err.Error())
			break
		}
		a.con.Run(string(msg))
	}
	return a, nil
}

func TestGate(t *testing.T) {
	world := &gameWorld{speed: 8}
	con := newConsole(t, world)
	registerDelete(con)
	app := gatedApp{remoteApp{con}, newGate()}
	app.Update(remoteLine("/delete north"))
	refused := "/delete is not taken remotely: only at the keyboard"
	wantLast(t, con, ntconsole.KindError, refused)
	wantPage(t, "remote", "`"+refused+"`")
	app.Update(remoteLine("/clear"))
	wantLast(t, con, ntconsole.KindError, "/clear is not taken remotely: it is not classified for remote use")
	app.Update(remoteLine("/speed 20"))
	if world.speed != 20 {
		t.Errorf("the speed is %v", world.speed)
	}
}

type remoteApp struct{ con *ntconsole.Model }

func (a remoteApp) Init() tea.Cmd  { return nil }
func (a remoteApp) View() tea.View { return tea.NewView("") }
func (a remoteApp) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case remoteLine:
		a.con.Run(string(msg))
	}
	return a, nil
}

func setSpeed(path string, out io.Writer) error {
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
	return nil
}

func TestRemote(t *testing.T) {
	dir, err := os.MkdirTemp("", "nt") // short: a socket's path has a small limit
	must(t, err)
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "s")

	con := newConsole(t, &gameWorld{speed: 8})
	p := tea.NewProgram(remoteApp{con}, tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutSignalHandler())
	ran, served := make(chan error, 1), make(chan error, 1)
	go func() { _, err := p.Run(); ran <- err }()
	ctx, cancel := context.WithCancel(context.Background())
	go func() { served <- serveRemote(ctx, p, con, path) }()
	defer func() {
		cancel()
		must(t, <-served)
		p.Quit()
		must(t, <-ran)
	}()

	var conn net.Conn
	for range 500 {
		if conn, err = net.Dial("unix", path); err == nil {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	must(t, err)
	defer conn.Close()
	must(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	in := bufio.NewScanner(conn)
	next := func() string {
		if !in.Scan() {
			t.Fatal("the server hung up:", in.Err())
		}
		return in.Text()
	}
	wantPage(t, "remote", "> "+next()+"\n")
	request := `{"op":"line","text":"/speed 20","id":"1"}`
	wantPage(t, "remote", "< "+request+"\n")
	fmt.Fprintln(conn, request)
	for range 3 { // the ack, the echo and the output, the ack in any place
		wantPage(t, "remote", "> "+next()+"\n")
	}

	var out strings.Builder
	must(t, setSpeed(path, &out))
	if out.String() != "speed 20\n" {
		t.Errorf("the client printed %q", out.String())
	}
}
