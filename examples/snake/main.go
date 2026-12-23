// Copyright (c) 2026 Neomantra Corp.

// Command snake is a small game with an ntconsole above it, whose commands
// change the game as it runs. Shift+tab, or a click, moves the keys between
// the two.
//
// game.go is the game, console.go the console's commands, and this file the
// Bubble Tea program that holds them: who gets the keys, and what is drawn.
package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/booba"
	"nimbleterminal.dev/booba/actions"
	"nimbleterminal.dev/booba/actions/bubblehelp"
	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/teaconsole"
)

type tickMsg struct{}

type app struct {
	game   *game
	con    *ntconsole.Model
	typing bool   // the console has the keys, not the game
	sign   string // the last text entered that was not a command

	w, h    int
	conAt   image.Rectangle // the console's cell, frame included
	boardAt image.Rectangle // the board's
	small   bool            // the board is drawn at half size
	frame   *ntconsole.Frame
	drag    ntconsole.Mouse // the last mouse event the console was given

	resume  chan context.Context // from a countdown that ended
	cancel  func()               // stops a countdown
	second  time.Duration        // of a countdown; tests shorten it
	crashed int                  // ticks since the crash, 0 for none
}

func newApp(seed uint64, store ntconsole.Store) *app {
	a := &app{
		game:   newGame(seed),
		typing: true,
		frame:  &ntconsole.Frame{Title: "console"},
		resume: make(chan context.Context, 1),
		cancel: func() {},
		second: time.Second,
	}
	a.game.autopilot = true // until someone steers
	a.con = a.newConsole(store)
	return a
}

func (a *app) Init() tea.Cmd { return tea.Batch(a.nextTick(), teaconsole.Wait(a.con.Log)) }

func (a *app) nextTick() tea.Cmd {
	return tea.Tick(time.Second/time.Duration(a.game.speed), func(time.Time) tea.Msg { return tickMsg{} })
}

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		a.place()
		a.con.SetSize(a.conAt.Dx(), a.conAt.Dy(), a.frame) // so it scrolls by the rows drawn
	case tickMsg:
		a.tick()
		cmd = a.nextTick()
	case teaconsole.ChangedMsg: // a goroutine wrote to the log: draw it, and wait for the next
		cmd = teaconsole.Wait(a.con.Log)
	case tea.PasteMsg:
		if a.typing {
			a.con.Update(teaconsole.PasteFrom(msg))
		}
	case tea.KeyPressMsg:
		cmd = a.key(teaconsole.KeyFrom(msg))
	case tea.MouseMsg:
		a.mouse(msg)
	}
	// A selection just made, or /stats copy, asked for the clipboard.
	if copied, _ := teaconsole.Copy(a.con); copied != nil {
		cmd = tea.Batch(cmd, copied)
	}
	return a, cmd
}

// mouse gives the keys to the cell that is clicked, and the console every
// event: it ignores a press outside it, and follows a drag that leaves it.
func (a *app) mouse(msg tea.MouseMsg) {
	if _, ok := msg.(tea.MouseClickMsg); ok {
		switch at := image.Pt(msg.Mouse().X, msg.Mouse().Y); {
		case at.In(a.conAt):
			a.typing = true
		case at.In(a.boardAt):
			a.typing = false
		}
	}
	if ev, ok := teaconsole.MouseFrom(msg, a.conAt.Min.X, a.conAt.Min.Y); ok {
		a.drag = ev
		a.con.Mouse(ev, a.con.Screen(), a.conAt.Dx(), a.conAt.Dy(), a.frame)
	}
}

// key gives a key to the cell that has them. Shift+tab moves them to the other.
func (a *app) key(k ntconsole.Key) tea.Cmd {
	name := k.String()
	if name == "shift+tab" {
		a.typing = !a.typing
		return nil
	}
	if a.typing {
		if !a.con.Update(k) && name == "ctrl+c" { // on an empty line
			return tea.Quit
		}
		return nil
	}
	switch name {
	case "/": // a command, so it is for the console
		a.typing = true
		a.con.Update(k)
	case "up", "w":
		a.steer(up)
	case "down", "s":
		a.steer(down)
	case "left", "a":
		a.steer(left)
	case "right", "d":
		a.steer(right)
	case "space":
		if a.game.paused {
			a.game.paused = false
			a.cancel()
		} else {
			a.pause()
		}
	case "enter":
		if a.game.over {
			a.game.restart()
		}
	case "q", "ctrl+c":
		return tea.Quit
	}
	return nil
}

func (a *app) steer(d point) {
	a.game.autopilot = false
	a.game.steer(d)
}

func (a *app) tick() {
	select {
	case countdown := <-a.resume:
		if countdown.Err() == nil { // not cancelled since
			a.game.paused = false
		}
	default:
	}
	if a.con.DragPastEdge() { // a pointer held still past the log's edge sends no events
		a.con.Mouse(a.drag, a.con.Screen(), a.conAt.Dx(), a.conAt.Dy(), a.frame)
	}
	g := a.game
	if g.paused || a.waiting() {
		return
	}
	g.step()
	switch {
	case !g.over:
		a.crashed = 0
	case a.crashed == 0:
		a.crashed = 1
		at := g.body[0].next(g.dir)
		a.con.Log.Add(ntconsole.KindInfo, fmt.Sprintf("crashed at %d,%d with score %d", at.x, at.y, g.score))
	case g.autopilot && a.crashed > g.speed: // a second on
		g.restart()
	default:
		a.crashed++
	}
}

// waiting reports that the snake holds still because nobody can steer it: the
// console has the keys, and the autopilot is off.
func (a *app) waiting() bool { return a.typing && !a.game.autopilot }

// place divides the screen, less a row for the status, between the console and
// the board under it. The board is drawn at half size if it does not fit in
// full, and the console gets the rows it leaves.
func (a *app) place() {
	const minRows = 8 // of the console
	h := max(0, a.h-1)
	board := boardH + 2 // the frame adds two; a square is two columns wide
	a.small = a.w < boardW*2+2 || h < board+minRows
	if a.small {
		board = boardH/2 + 2
	}
	split := max(h-board, min(h, minRows))
	a.conAt = image.Rect(0, 0, a.w, split)
	a.boardAt = image.Rect(0, split, a.w, h)
}

var (
	bright = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("222"))
	accent = lipgloss.NewStyle().Foreground(lipgloss.Color("75")) // as the console's title
	faint  = lipgloss.NewStyle().Faint(true)
)

func (a *app) View() tea.View {
	a.frame.Dim = !a.typing
	con := ntconsole.RenderTermFramed(a.con.Screen(), a.conAt.Dx(), a.conAt.Dy(), ntconsole.DefaultTermTheme(), a.frame)
	rows := make([]string, a.h)
	copy(rows, strings.Split(con, "\n"))
	copy(rows[a.boardAt.Min.Y:], a.board(a.boardAt.Dx(), a.boardAt.Dy()))
	if a.h > 0 {
		rows[a.h-1] = a.status()
	}
	for i := range rows {
		rows[i] = ansi.Truncate(rows[i], a.w, "")
	}
	v := tea.NewView(strings.Join(rows, "\n"))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// board draws the board in a frame of w by h, with the sign in its lower edge.
func (a *app) board(w, h int) []string {
	if w < 2 || h < 2 {
		return make([]string, h)
	}
	title := accent
	if a.typing {
		title = faint
	}
	var squares []string
	if a.small { // a character is two squares, one above the other
		for y := 0; y < boardH; y += 2 {
			var b strings.Builder
			for x := range boardW {
				b.WriteString(lipgloss.NewStyle().Foreground(a.color(x, y)).Background(a.color(x, y+1)).Render("▀"))
			}
			squares = append(squares, b.String())
		}
	} else { // a square is two columns, about as wide as a row is high
		for y := range boardH {
			var b strings.Builder
			for x := range boardW {
				b.WriteString(lipgloss.NewStyle().Background(a.color(x, y)).Render("  "))
			}
			squares = append(squares, b.String())
		}
	}
	rows := []string{edge("╭", "snake", title, "╮", w)}
	top := max(0, (h-2-len(squares))/2)
	for y := range h - 2 {
		row := ""
		if y >= top && y-top < len(squares) {
			row = squares[y-top]
		}
		row = ansi.Truncate(row, w-2, "")
		left := (w - 2 - ansi.StringWidth(row)) / 2
		right := w - 2 - ansi.StringWidth(row) - left
		rows = append(rows, faint.Render("│")+strings.Repeat(" ", left)+row+strings.Repeat(" ", right)+faint.Render("│"))
	}
	return append(rows, edge("╰", a.sign, bright, "╯", w))
}

// edge is the top or bottom of a frame w wide, with text set into it.
func edge(left, text string, style lipgloss.Style, right string, w int) string {
	text = ansi.Truncate(text, max(0, w-6), "…")
	if text == "" {
		return faint.Render(left + strings.Repeat("─", w-2) + right)
	}
	return faint.Render(left+"─ ") + style.Render(text) + faint.Render(" "+strings.Repeat("─", w-5-ansi.StringWidth(text))+right)
}

// color is that of the board's square at x, y.
func (a *app) color(x, y int) color.Color {
	switch p := (point{x, y}); {
	case p == a.game.body[0]:
		return lipgloss.Color("114")
	case a.game.walls[p]:
		return lipgloss.Color("60")
	case p == a.game.food:
		return lipgloss.Color("167")
	case a.game.blocked(p):
		return lipgloss.Color("71")
	}
	return lipgloss.Color("235")
}

func (a *app) status() string {
	g := a.game
	s := fmt.Sprintf(" score %d · %s · speed %d", g.score, g.level, g.speed)
	switch {
	case g.over && !g.autopilot:
		s += " · crashed, enter plays again"
	case g.paused:
		s += " · paused"
	case g.autopilot:
		s += " · autopilot"
	case a.waiting():
		s += " · waiting"
	}
	keys := "shift+tab console · q quit "
	if a.typing {
		keys = "shift+tab game "
	}
	gap := a.w - ansi.StringWidth(s) - ansi.StringWidth(keys)
	if gap < 1 {
		return s
	}
	return s + strings.Repeat(" ", gap) + faint.Render(keys)
}

// help is the keys that work now, which the browser page shows as buttons.
func (a *app) help() bubblehelp.Description {
	bind := func(label string, keys ...string) key.Binding {
		return key.NewBinding(key.WithKeys(keys...), key.WithHelp(keys[0], label))
	}
	keys := helpKeys{
		bind("Console", "shift+tab"), bind("Commands", "/"),
		bind("Up", "up"), bind("Down", "down"), bind("Left", "left"), bind("Right", "right"),
		bind("Pause", "space"), bind("Play again", "enter"), bind("Quit", "q"),
	}
	if a.typing {
		keys = helpKeys{bind("Game", "shift+tab"), bind("Complete", "tab"), bind("Run", "enter"), bind("Older", "up"), bind("Newer", "down")}
	}
	g, cell := a.game, "game"
	if a.typing {
		cell = "console"
	}
	return bubblehelp.Description{
		Context: "ntconsole-snake",
		Keys:    keys,
		Status: actions.ProgramStatus{App: "ntconsole", Summary: fmt.Sprintf(
			"snake: level=%s speed=%d autopilot=%s paused=%s keys=%s sign=%q",
			g.level, g.speed, onOff(g.autopilot), onOff(g.paused), cell, a.sign)},
	}
}

type helpKeys []key.Binding

func (k helpKeys) ShortHelp() []key.Binding { return k }

// FullHelp is what a More button would add, and there is no more.
func (k helpKeys) FullHelp() [][]key.Binding { return nil }

func run() error {
	a := newApp(uint64(time.Now().UnixNano()), historyStore())
	// booba runs the program in a terminal or, built for js/wasm, in a page.
	m, err := bubblehelp.NewModelWithFallback(a, func(tea.Model) bubblehelp.Description { return a.help() }, bubblehelp.ModelOptions{})
	if err != nil {
		return err
	}
	return booba.Run(m)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
