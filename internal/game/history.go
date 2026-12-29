package game

import (
	"slices"
	"time"
)

// Keep two independent checkpoints: before the latest selection and before
// the latest ruling. Package data stays shared. Connection state never rolls
// back, including after a player reconnects on a different device.
type checkpoint struct {
	phase, chooser string
	round          int
	board          []Theme
	play           *play
	players        map[string]Player
	remaining      time.Duration
}

func (g *Game) clearHistory() {
	g.selection, g.ruling = nil, nil
}

func cloneBoard(board []Theme) []Theme {
	rows := slices.Clone(board)
	for i := range rows {
		rows[i].Cells = slices.Clone(board[i].Cells)
	}
	return rows
}

func (g *Game) save(now time.Time) *checkpoint {
	c := &checkpoint{
		phase: g.phase, chooser: g.chooser, round: g.round,
		board: cloneBoard(g.board), players: make(map[string]Player),
	}
	if g.play != nil {
		q := *g.play
		q.bidders = slices.Clone(q.bidders)
		c.play = &q
	}
	if !g.deadline.IsZero() {
		c.remaining = g.deadline.Sub(now)
	}
	for _, p := range g.players {
		if g.playing(p) {
			c.players[p.ID] = *p
		}
	}
	return c
}

func (g *Game) restore(c *checkpoint, now time.Time) {
	g.enter(c.phase)
	g.round, g.chooser, g.board, g.play = c.round, c.chooser, c.board, c.play
	if c.remaining > 0 {
		g.setTimer(now, c.remaining)
	}
	for _, p := range g.players {
		if prior, ok := c.players[p.ID]; ok {
			prior.Online = p.Online
			if c == g.ruling {
				// The buzzer lock runs independently of a ruling. Its live
				// deadline already accounts for elapsed time and pauses.
				prior.FalseStartUntil = p.FalseStartUntil
			}
			*p = prior
		}
	}
	g.ruling = nil
	if c == g.selection {
		g.selection = nil
	}
}
