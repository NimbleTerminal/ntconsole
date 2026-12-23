// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/booba/actions/bubblehelp"
	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/teaconsole"
)

func newTestApp(t *testing.T) *app {
	t.Helper()
	a := newApp(1, ntconsole.NewMemoryStore())
	a.game.autopilot = false
	a.second = time.Millisecond
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return a
}

func press(a *app, code rune) tea.Cmd {
	_, cmd := a.Update(tea.KeyPressMsg{Code: code})
	return cmd
}

// swap gives the keys to the other cell.
func swap(a *app) { a.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}) }

// toGame gives the keys to the game.
func toGame(a *app) {
	if a.typing {
		swap(a)
	}
}

func typeText(a *app, s string) {
	for _, r := range s {
		a.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// enter enters line in the console.
func enter(a *app, line string) {
	if !a.typing {
		swap(a)
	}
	typeText(a, line)
	press(a, tea.KeyEnter)
}

func logText(a *app) string {
	var b strings.Builder
	for _, e := range a.con.Log.Entries() {
		fmt.Fprintf(&b, "%s: %s\n", e.Kind, e.Text)
	}
	return b.String()
}

func wantLog(t *testing.T, a *app, want string) {
	t.Helper()
	if got := logText(a); !strings.Contains(got, want) {
		t.Errorf("log lacks %q:\n%s", want, got)
	}
}

func TestShiftTabMovesTheKeysBetweenTheCells(t *testing.T) {
	a := newTestApp(t)
	press(a, tea.KeyDown)
	typeText(a, "q`")
	if len(a.game.turns) != 0 || a.con.Editor.Value() != "q`" {
		t.Errorf("at the start the console lacks the keys: turns %d, line %q", len(a.game.turns), a.con.Editor.Value())
	}
	swap(a)
	press(a, tea.KeyDown)
	typeText(a, "w")
	if len(a.game.turns) != 2 || a.con.Editor.Value() != "q`" {
		t.Errorf("shift+tab did not give the game the keys: turns %d, line %q", len(a.game.turns), a.con.Editor.Value())
	}
	swap(a)
	typeText(a, "x")
	if len(a.game.turns) != 2 || a.con.Editor.Value() != "q`x" {
		t.Errorf("shift+tab did not give them back: turns %d, line %q", len(a.game.turns), a.con.Editor.Value())
	}
}

func TestAClickGivesACellTheKeys(t *testing.T) {
	for _, size := range [][2]int{{120, 32}, {100, 32}, {80, 24}, {39, 22}} {
		a := newTestApp(t)
		a.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		click := func(x, y int) {
			a.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
			a.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
		}
		for _, tt := range []struct {
			name   string
			x, y   int
			typing bool
		}{
			{"the board's first cell", a.boardAt.Min.X, a.boardAt.Min.Y, false},
			{"the console's last cell", a.conAt.Max.X - 1, a.conAt.Max.Y - 1, true},
			{"the board's last cell", a.boardAt.Max.X - 1, a.boardAt.Max.Y - 1, false},
			{"the status line", 0, size[1] - 1, false}, // as it was
			{"the console's first cell", a.conAt.Min.X, a.conAt.Min.Y, true},
			{"the status line again", 0, size[1] - 1, true},
		} {
			if click(tt.x, tt.y); a.typing != tt.typing {
				t.Errorf("at %v a click on %s: typing %v", size, tt.name, a.typing)
			}
		}
	}
}

func TestOnlyTheCellWithTheKeysIsBright(t *testing.T) {
	a := newTestApp(t)
	const consoleTitle, boardTitle = "\x1b[38;5;75mconsole", "\x1b[38;5;75msnake"
	if v := a.View().Content; !strings.Contains(v, consoleTitle) || strings.Contains(v, boardTitle) {
		t.Error("while typing, the console is not the bright cell")
	}
	swap(a)
	if v := a.View().Content; strings.Contains(v, consoleTitle) || !strings.Contains(v, boardTitle) {
		t.Error("while playing, the board is not the bright cell")
	}
}

func TestSlashInTheGameStartsACommand(t *testing.T) {
	a := newTestApp(t)
	toGame(a)
	typeText(a, "/")
	if !a.typing || a.con.Editor.Value() != "/" || !a.con.Busy() {
		t.Errorf("typing %v, line %q, menu %v", a.typing, a.con.Editor.Value(), a.con.Busy())
	}
	press(a, tea.KeyEscape)
	press(a, tea.KeyEscape)
	if !a.typing {
		t.Error("esc took the keys from the console")
	}
}

func TestSteeringTakesOverFromTheAutopilot(t *testing.T) {
	a := newTestApp(t)
	a.game.autopilot = true
	toGame(a)
	press(a, tea.KeyUp)
	if a.game.autopilot {
		t.Error("the autopilot still steers")
	}
}

func TestLevelCompletesANameWithASpace(t *testing.T) {
	a := newTestApp(t)
	typeText(a, "/level tw")
	press(a, tea.KeyTab)
	if got := a.con.Editor.Value(); got != `/level "Two Rooms" ` {
		t.Fatalf("completed to %q", got)
	}
	press(a, tea.KeyEnter)
	if a.game.level != "Two Rooms" {
		t.Errorf("level = %q", a.game.level)
	}
	enter(a, "/level attic")
	wantLog(t, a, `error: no level "attic"`)
}

func TestSpeedReportsSetsAndRefuses(t *testing.T) {
	a := newTestApp(t)
	enter(a, "/speed")
	wantLog(t, a, "output: speed 8")
	enter(a, "/speed 20")
	if a.game.speed != 20 {
		t.Errorf("speed = %d", a.game.speed)
	}
	for _, line := range []string{"/speed 99", "/speed fast"} {
		enter(a, line)
		if a.game.speed != 20 {
			t.Errorf("%s set speed %d", line, a.game.speed)
		}
	}
	wantLog(t, a, "error: speed is 1 to 30")
}

func TestResumeCountsDownInTheBackground(t *testing.T) {
	a := newTestApp(t)
	enter(a, "/resume")
	wantLog(t, a, "error: resume is unavailable: the game is not paused")
	enter(a, "/pause")
	enter(a, "/resume 2")
	if !a.game.paused {
		t.Fatal("resumed before the countdown ended")
	}
	waitFor(t, a, func() bool { return !a.game.paused })
	wantLog(t, a, "output: 2… 1… go")
}

func TestPauseCancelsACountdown(t *testing.T) {
	a := newTestApp(t)
	a.second = 50 * time.Millisecond // long enough to cancel
	enter(a, "/pause")
	enter(a, "/resume 2")
	enter(a, "/pause")
	waitFor(t, a, func() bool { return strings.Contains(logText(a), "cancelled") })
	time.Sleep(10 * time.Millisecond)
	a.Update(tickMsg{})
	if !a.game.paused || strings.Contains(logText(a), "go\n") {
		t.Errorf("the cancelled countdown went on; paused %v, log:\n%s", a.game.paused, logText(a))
	}
}

func waitFor(t *testing.T, a *app, done func() bool) {
	t.Helper()
	for range 500 {
		a.Update(tickMsg{})
		if done() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out; log:\n%s", logText(a))
}

func TestTheGameWaitsWhileYouTypeUnlessTheAutopilotPlays(t *testing.T) {
	a := newTestApp(t)
	head := a.game.body[0]
	a.Update(tickMsg{})
	if a.game.body[0] != head {
		t.Error("the snake moved while the console had the keys")
	}
	if status := ansi.Strip(a.status()); !strings.Contains(status, "waiting") {
		t.Errorf("the status does not say why the snake is still: %q", status)
	}
	a.game.autopilot = true
	a.Update(tickMsg{})
	if a.game.body[0] == head {
		t.Error("the autopilot stopped while the console had the keys")
	}
}

func TestTextIsASignOnTheBoard(t *testing.T) {
	a := newTestApp(t)
	enter(a, "don't panic")
	if a.sign != "don't panic" || !strings.Contains(ansi.Strip(a.View().Content), "don't panic") {
		t.Errorf("sign = %q", a.sign)
	}
}

func TestStatsCanBeCopied(t *testing.T) {
	a := newTestApp(t)
	enter(a, "/stats")
	wantLog(t, a, "output: score 0, best 0, length 3, level Open, speed 8")
	a.con.Run("/stats copy")
	if got, ok := a.con.TakeCopy(); !ok || got != "score 0, best 0, length 3, level Open, speed 8" {
		t.Errorf("copied %q, %v", got, ok)
	}
}

func TestACrashIsLoggedAndTheAutopilotPlaysOn(t *testing.T) {
	a := newTestApp(t)
	toGame(a)
	a.game.body = []point{{5, 5}, {5, 6}, {6, 6}, {6, 5}, {6, 4}}
	a.game.dir = up
	a.game.steer(right)
	a.Update(tickMsg{})
	wantLog(t, a, "info: crashed at 6,5 with score 0")
	a.Update(tickMsg{})
	if strings.Count(logText(a), "crashed") != 1 {
		t.Error("one crash was logged twice")
	}
	a.game.autopilot = true
	for range 100 {
		a.Update(tickMsg{})
	}
	if a.game.over {
		t.Error("the autopilot did not start again")
	}
}

func TestQuit(t *testing.T) {
	quits := func(cmd tea.Cmd) bool {
		if cmd == nil {
			return false
		}
		_, ok := cmd().(tea.QuitMsg)
		return ok
	}
	a := newTestApp(t)
	toGame(a)
	if !quits(press(a, 'q')) {
		t.Error("q did not quit the game")
	}
	swap(a)
	typeText(a, "q")
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	if _, cmd := a.Update(ctrlC); quits(cmd) || a.con.Editor.Value() != "" {
		t.Error("the first ctrl+c did not only clear the line")
	}
	if _, cmd := a.Update(ctrlC); !quits(cmd) {
		t.Error("ctrl+c on an empty line did not quit")
	}
}

func TestTheMouseScrollsAndSelectsInTheConsole(t *testing.T) {
	a := newTestApp(t)
	toGame(a)
	for i := range 60 {
		a.con.Log.Add(ntconsole.KindInfo, fmt.Sprint("line ", i))
	}
	at := a.conAt.Min
	a.Update(tea.MouseWheelMsg{X: a.boardAt.Min.X + 5, Y: a.boardAt.Min.Y + 3, Button: tea.MouseWheelUp})
	if !a.con.Screen().Following {
		t.Error("the wheel over the board scrolled the console")
	}
	a.Update(tea.MouseWheelMsg{X: at.X + 5, Y: at.Y + 3, Button: tea.MouseWheelUp})
	if a.con.Screen().Following || a.typing {
		t.Error("the wheel over the console did not only scroll it")
	}
	a.Update(tea.MouseClickMsg{X: at.X + 1, Y: at.Y + 3, Button: tea.MouseLeft})
	a.Update(tea.MouseMotionMsg{X: at.X + 6, Y: at.Y + 3, Button: tea.MouseLeft})
	if _, ok := a.con.Selection(); !ok || !a.typing {
		t.Error("a drag did not select and take the keys")
	}
	// The drag goes on over the board, and ends there.
	a.Update(tea.MouseMotionMsg{X: a.boardAt.Min.X + 6, Y: a.boardAt.Max.Y - 1, Button: tea.MouseLeft})
	_, cmd := a.Update(tea.MouseReleaseMsg{X: a.boardAt.Min.X + 6, Y: a.boardAt.Max.Y - 1, Button: tea.MouseLeft})
	if cmd == nil || !a.typing {
		t.Error("the release over the board did not copy the selection")
	}
}

func TestViewFillsTheScreenExactly(t *testing.T) {
	for _, typing := range []bool{false, true} {
		for _, size := range [][2]int{{200, 60}, {120, 32}, {100, 32}, {80, 24}, {66, 21}, {39, 22}, {39, 12}, {30, 10}, {12, 6}, {5, 3}, {1, 1}, {0, 0}} {
			a := newTestApp(t)
			a.typing = typing
			a.sign = "a sign long enough that it cannot fit in a narrow terminal, nor under the board in a wide one"
			a.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			rows := strings.Split(a.View().Content, "\n")
			if len(rows) != max(size[1], 1) {
				t.Errorf("typing %v at %v: %d rows", typing, size, len(rows))
			}
			for i, r := range rows {
				if w := ansi.StringWidth(r); w > size[0] {
					t.Errorf("typing %v at %v: row %d is %d wide", typing, size, i, w)
				}
			}
		}
	}
}

func TestTheConsoleIsAboveTheWholeBoard(t *testing.T) {
	const large, small = boardW * boardH, boardW * boardH / 2 // characters drawn; a small one is two squares
	for _, tt := range []struct{ w, h, squares int }{
		{200, 60, large}, {100, 32, large}, {66, 29, large},
		{66, 28, small}, {65, 40, small}, {118, 27, small}, {80, 24, small}, // the last two a page, and a plain terminal
		{39, 22, small}, // a phone
	} {
		a := newTestApp(t)
		a.Update(tea.WindowSizeMsg{Width: tt.w, Height: tt.h})
		if got := strings.Count(a.View().Content, "48;5;"); got != tt.squares {
			t.Errorf("at %dx%d %d squares are drawn, not %d", tt.w, tt.h, got, tt.squares)
		}
		con, board := a.conAt, a.boardAt
		if con.Min != image.Pt(0, 0) || con.Max.X != tt.w || board.Min != image.Pt(0, con.Max.Y) || board.Max != image.Pt(tt.w, tt.h-1) {
			t.Errorf("at %dx%d the console is at %v and the board at %v", tt.w, tt.h, con, board)
		}
		if con.Dy() < 8 {
			t.Errorf("at %dx%d the console has only %d rows", tt.w, tt.h, con.Dy())
		}
	}
}

func TestTheStatusLineSaysHowToSwap(t *testing.T) {
	a := newTestApp(t)
	a.game.load("Two Rooms") // the longest name
	a.game.autopilot, a.game.score, a.game.best, a.game.speed = true, 88, 88, 30
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	for range 2 {
		rows := strings.Split(ansi.Strip(a.View().Content), "\n")
		if last := rows[len(rows)-1]; !strings.Contains(last, "shift+tab") {
			t.Errorf("typing %v, status = %q", a.typing, last)
		}
		swap(a)
	}
}

// The page has a More button if there is a full list, so there is none: every
// button is already in the short one.
func TestThePageShowsEveryButtonWithoutMore(t *testing.T) {
	a := newTestApp(t)
	for _, want := range []int{5, 9} { // the console's, then the game's
		s, skipped, err := bubblehelp.Snapshot(a.help().Keys, "test", "test", 1, bubblehelp.Options{})
		if err != nil || len(skipped) > 0 {
			t.Fatalf("err %v, skipped %v", err, skipped)
		}
		if len(s.Actions) != want || len(s.Short) != want || len(s.Full) != 0 {
			t.Errorf("%d actions, %d short, %d full groups; want %d, %d, 0", len(s.Actions), len(s.Short), len(s.Full), want, want)
		}
		swap(a)
	}
}

func TestEveryCommandHasHelp(t *testing.T) {
	a := newTestApp(t)
	for _, c := range a.con.Registry.Commands() {
		if c.Summary == "" || c.Usage == "" {
			t.Errorf("%s lacks a summary or usage", c.Name)
		}
	}
}

func TestLogChangesWakeTheProgram(t *testing.T) {
	a := newTestApp(t)
	if _, cmd := a.Update(teaconsole.ChangedMsg{}); cmd == nil {
		t.Error("ChangedMsg did not re-arm the wait")
	}
}
