// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"slices"
	"testing"
)

func TestSnakeMovesAndWrapsAtTheEdge(t *testing.T) {
	g := newGame(1)
	g.food = point{0, 0}
	g.body = []point{{boardW - 1, 5}, {boardW - 2, 5}}
	g.dir = right
	g.step()
	if want := []point{{0, 5}, {boardW - 1, 5}}; !slices.Equal(g.body, want) {
		t.Errorf("body = %v, want %v", g.body, want)
	}
}

func TestSnakeEatsGrowsAndScores(t *testing.T) {
	g := newGame(1)
	g.body = []point{{5, 5}, {4, 5}}
	g.dir, g.food = right, point{6, 5}
	g.step()
	if len(g.body) != 3 || g.score != 1 || g.best != 1 {
		t.Errorf("after eating: length %d, score %d, best %d", len(g.body), g.score, g.best)
	}
	if g.food == (point{6, 5}) || g.blocked(g.food) {
		t.Errorf("new food at %v is on the snake or a wall", g.food)
	}
}

func TestSteerIgnoresReversingIntoItself(t *testing.T) {
	g := newGame(1)
	g.body = []point{{5, 5}, {4, 5}, {3, 5}}
	g.dir = right
	g.steer(left)
	g.step()
	if g.over || g.body[0] != (point{6, 5}) {
		t.Errorf("reversing: over %v, head %v", g.over, g.body[0])
	}
	g.steer(up)
	g.step()
	if g.body[0] != (point{6, 4}) {
		t.Errorf("after up: head %v", g.body[0])
	}
}

func TestSnakeCrashesIntoWallsAndItself(t *testing.T) {
	g := newGame(1)
	if !g.load("two rooms") {
		t.Fatal("no level two rooms (names ignore case)")
	}
	var wall point
	for p := range g.walls {
		if p.x > 1 && !g.walls[point{p.x - 1, p.y}] {
			wall = p
			break
		}
	}
	g.body = []point{{wall.x - 1, wall.y}, {wall.x - 2, wall.y}}
	g.dir, g.food = right, point{0, 0}
	g.step()
	if !g.over || g.body[0] != (point{wall.x - 1, wall.y}) {
		t.Errorf("into the wall at %v: over %v, head %v", wall, g.over, g.body[0])
	}
	g.step()
	if g.body[0] != (point{wall.x - 1, wall.y}) {
		t.Error("the snake moved after the game was over")
	}

	g = newGame(1)
	g.food = point{0, 0}
	g.body = []point{{5, 5}, {5, 6}, {6, 6}, {6, 5}, {6, 4}}
	g.dir = up
	g.steer(right)
	g.step()
	if !g.over {
		t.Error("the snake ran through itself")
	}
}

func TestLoadUnknownLevelChangesNothing(t *testing.T) {
	g := newGame(1)
	g.score = 4
	if g.load("nowhere") || g.score != 4 || g.level != "Open" {
		t.Errorf("load of an unknown level: level %q, score %d", g.level, g.score)
	}
}

func TestAutopilotEatsOnEveryLevel(t *testing.T) {
	for _, l := range levels {
		g := newGame(7)
		g.load(l.name)
		g.autopilot = true
		for range 2000 {
			g.step()
			if g.over || g.score >= 10 {
				break
			}
		}
		if g.score < 10 {
			t.Errorf("%s: score %d, over %v", l.name, g.score, g.over)
		}
	}
}
