// Copyright (c) 2026 Neomantra Corp.

package main

import (
	"math/rand/v2"
	"slices"
	"strings"
)

// The board, in squares. Its edges join: a snake that leaves on the right
// comes back on the left.
const boardW, boardH = 32, 18

type point struct{ x, y int }

var up, down, left, right = point{0, -1}, point{0, 1}, point{-1, 0}, point{1, 0}

// next is the square beside p in direction d, around the edge if need be.
func (p point) next(d point) point {
	return point{(p.x + d.x + boardW) % boardW, (p.y + d.y + boardH) % boardH}
}

// levels are the boards; wall says which squares are solid.
var levels = []struct {
	name, note string
	wall       func(x, y int) bool
}{
	{"Open", "no walls", func(x, y int) bool { return false }},
	{"Pillars", "eight pillars", func(x, y int) bool { return x%8 >= 5 && x%8 <= 6 && y%8 >= 4 && y%8 <= 5 }},
	{"Two Rooms", "a wall with two doors", func(x, y int) bool {
		return x == boardW/2 && y != 4 && y != boardH-5
	}},
}

// game is the snake and its board. It knows nothing of the console.
type game struct {
	level string
	walls map[point]bool
	body  []point // the head first
	dir   point
	turns []point // steering not yet taken, one turn a step
	food  point

	score, best int
	speed       int // steps a second
	paused      bool
	over        bool
	autopilot   bool

	rng *rand.Rand
}

func newGame(seed uint64) *game {
	g := &game{speed: 8, rng: rand.New(rand.NewPCG(seed, seed))}
	g.load("Open")
	return g
}

// load starts the named level, ignoring case, and reports whether there is one.
func (g *game) load(name string) bool {
	for _, l := range levels {
		if !strings.EqualFold(l.name, name) {
			continue
		}
		g.level, g.walls = l.name, map[point]bool{}
		for y := range boardH {
			for x := range boardW {
				if l.wall(x, y) {
					g.walls[point{x, y}] = true
				}
			}
		}
		g.restart()
		return true
	}
	return false
}

func (g *game) restart() {
	g.body = []point{{4, 9}, {3, 9}, {2, 9}}
	g.dir, g.turns = right, nil
	g.score, g.over = 0, false
	g.placeFood()
}

func (g *game) blocked(p point) bool { return g.walls[p] || slices.Contains(g.body, p) }

func (g *game) placeFood() {
	for {
		g.food = point{g.rng.IntN(boardW), g.rng.IntN(boardH)}
		if !g.blocked(g.food) {
			return
		}
	}
}

// steer turns the snake at its next step. Two turns can wait, so a quick
// U-turn is not lost.
func (g *game) steer(d point) {
	if len(g.turns) < 2 {
		g.turns = append(g.turns, d)
	}
}

// step moves the snake one square.
func (g *game) step() {
	if g.over {
		return
	}
	if g.autopilot {
		g.turns = []point{g.route()}
	}
	if len(g.turns) > 0 {
		if d := g.turns[0]; d.x != -g.dir.x || d.y != -g.dir.y { // not back into itself
			g.dir = d
		}
		g.turns = g.turns[1:]
	}
	head := g.body[0].next(g.dir)
	ate := head == g.food
	if !ate { // the tail moves out of the way first
		tail := g.body[len(g.body)-1]
		g.body = g.body[:len(g.body)-1]
		if g.blocked(head) {
			g.body = append(g.body, tail)
			g.over = true
			return
		}
	}
	g.body = slices.Insert(g.body, 0, head)
	if ate {
		g.score++
		g.best = max(g.best, g.score)
		g.placeFood()
	}
}

// route is the autopilot: the first turn of a shortest way to the food, or
// any turn that does not crash when there is none.
func (g *game) route() point {
	head := g.body[0]
	first := map[point]point{head: {}} // squares reached, and the turn that led there
	queue := []point{head}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, d := range []point{up, down, left, right} {
			q := p.next(d)
			if _, seen := first[q]; seen || g.blocked(q) {
				continue
			}
			first[q] = first[p]
			if p == head {
				first[q] = d
			}
			if q == g.food {
				return first[q]
			}
			queue = append(queue, q)
		}
	}
	for _, d := range []point{up, down, left, right} {
		if !g.blocked(head.next(d)) {
			return d
		}
	}
	return g.dir
}
