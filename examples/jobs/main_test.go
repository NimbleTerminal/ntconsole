// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/ntconsole/blocks"
)

// player uses the program as a person would.
type player struct {
	t *testing.T
	*app
}

func newPlayer(t *testing.T) player {
	a := newApp()
	a.tenth = 0 // no waiting
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return player{t, a}
}

func (p player) enter(line string) {
	p.t.Helper()
	p.typed(line)
	p.press(tea.KeyEnter, 0)
	for end := time.Now().Add(10 * time.Second); slices.ContainsFunc(p.con.Feed.Blocks(), func(b *blocks.Block) bool { return b.Info().State == blocks.Running }); {
		if time.Now().After(end) {
			p.t.Fatal("a step does not finish")
		}
		time.Sleep(time.Millisecond)
	}
}

func (p player) typed(line string) {
	for _, r := range line {
		p.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (p player) press(code rune, mod tea.KeyMod) { p.Update(tea.KeyPressMsg{Code: code, Mod: mod}) }

// rows is the screen from the last line entered on, with one space for each
// gap before a note, and without the prompt.
func (p player) rows() string {
	var rows []string
	for _, l := range strings.Split(ansi.Strip(p.View().Content), "\n") {
		l = strings.TrimRight(l, " ")
		body := strings.TrimLeft(l, " ")
		if strings.HasPrefix(l, "> /") {
			rows = nil
		}
		rows = append(rows, l[:len(l)-len(body)]+strings.Join(strings.Fields(body), " "))
	}
	return strings.Join(rows[:len(rows)-1], "\n")
}

func (p player) want(rows ...string) {
	p.t.Helper()
	if got, want := p.rows(), strings.Join(rows, "\n"); got != want {
		p.t.Errorf("the screen shows\n%s\n\nwant\n%s", got, want)
	}
}

func TestJobs(t *testing.T) {
	p := newPlayer(t)
	p.enter("/build")
	p.want(
		"> /build",
		"▸ ✓ fetch sprites 0.0 s",
		"▾ ✗ compile maps 1 map failed",
		"  hall-1.txt: ok",
		"  hall-2.txt:14: no way out of the room",
		"  hall-3.txt: ok",
		"▸ ✓ pack sounds 0.0 s",
		"▸ ✓ write the index 0.0 s",
	)

	// The failed step is marked, and run again.
	p.press(tea.KeyUp, tea.ModAlt)
	p.press(tea.KeyUp, 0)
	p.press(tea.KeyUp, 0)
	p.enter("/retry")
	p.want("> /retry")
	p.press(tea.KeyPgUp, 0)
	if got := ansi.Strip(p.View().Content); !strings.Contains(got, "hall-2.txt: ok") || strings.Contains(got, "✗") {
		t.Errorf("after a retry the screen shows\n%s", got)
	}

	p.enter("/quests")
	p.want(
		"> /quests",
		"▾ quests 1 of 3",
		"  ✓ light the beacon",
		"  … find the key to the north gate",
		"  ✗ save the bridge",
	)
	p.press('t', tea.ModCtrl)
	p.press('t', tea.ModCtrl)
	p.want("> /quests", "▸ quests 1 of 3")

	p.enter("/retry")
	p.want("> /retry", "mark a step first: alt+up, up and down, then type /retry")
}

// Something that is not a step is not run again, nor a step that is running.
func TestRetryRefuses(t *testing.T) {
	p := newPlayer(t)
	p.enter("/quests")
	p.press(tea.KeyUp, tea.ModAlt)
	p.enter("/retry")
	p.want("> /retry", "quests is not a step of the build")

	p.con.Feed.Add(blocks.Info{Title: steps[0].name, State: blocks.Running})
	p.press(tea.KeyUp, tea.ModAlt)
	p.typed("/retry")
	p.press(tea.KeyEnter, 0)
	p.want("> /retry", "fetch sprites is still running")
}

func TestQuit(t *testing.T) {
	p := newPlayer(t)
	p.typed("x")
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	if _, cmd := p.Update(ctrlC); cmd != nil {
		t.Error("ctrl+c on a line quits")
	}
	if _, cmd := p.Update(ctrlC); cmd == nil {
		t.Error("ctrl+c on an empty line does not quit")
	}
}
