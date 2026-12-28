package game

import (
	"errors"
	"slices"
	"time"
)

func (g *Game) clearPlay() {
	g.play = nil
	for _, p := range g.players {
		*p = Player{ID: p.ID, Name: p.Name, Role: p.Role, Online: p.Online, Score: p.Score}
	}
}

func (g *Game) finish() {
	g.clearPlay()
	g.chooser, g.board = "", nil
	g.pausedAt = time.Time{}
	g.enter("finished")
}

func (g *Game) reset() {
	g.finish()
	g.round, g.solo = 0, false
	for _, p := range g.players {
		p.Score = 0
	}
	g.phase = "lobby"
}

func (g *Game) firstPlayer() string {
	var first *Player
	finalistsOnly := g.pack.Rounds[g.round].Final && g.hasPositiveScore()
	for _, p := range g.players {
		if !g.playing(p) || finalistsOnly && p.Score <= 0 {
			continue
		}
		if first == nil || p.Online && !first.Online || p.Online == first.Online && p.Score < first.Score {
			first = p
		}
	}
	if first == nil {
		return ""
	}
	return first.ID
}

func (g *Game) startRound(index int, now time.Time) {
	g.clearPlay()
	for i := index; i < len(g.pack.Rounds); i++ {
		r := &g.pack.Rounds[i]
		g.round = i
		g.board = make([]Theme, len(r.Themes))
		for j, t := range r.Themes {
			row := Theme{Name: t.Name, Comments: t.Comments, Cells: make([]Cell, len(t.Questions)), Eliminated: true}
			for k, q := range t.Questions {
				row.Cells[k] = Cell{Price: q.Price}
				if q.Price >= 0 {
					row.Eliminated = false
				}
			}
			g.board[j] = row
		}
		if g.themeCount() == 0 {
			continue
		}
		g.chooser = g.firstPlayer()
		if r.Final && g.themeCount() > 1 {
			g.enter("eliminate")
		} else if r.Final {
			g.pickFinal(now)
		} else {
			g.enter("board")
		}
		return
	}
	g.finish()
}

func (g *Game) themeCount() int {
	n := 0
	for _, t := range g.board {
		if !t.Eliminated {
			n++
		}
	}
	return n
}

func (g *Game) available(theme, question int) bool {
	if theme < 0 || theme >= len(g.board) || g.board[theme].Eliminated {
		return false
	}
	cells := g.board[theme].Cells
	return question >= 0 && question < len(cells) && cells[question].Price >= 0 && !cells[question].Used
}

func (g *Game) eliminate(theme int, now time.Time) error {
	if theme < 0 || theme >= len(g.board) || g.board[theme].Eliminated {
		return errors.New("Тема недоступна")
	}
	g.clearHistory()
	g.selection = g.save(now)
	g.board[theme].Eliminated = true
	if g.themeCount() == 1 {
		g.pickFinal(now)
		return nil
	}

	// Alternate between players still at the table, preserving the seating order.
	i := slices.IndexFunc(g.players, func(p *Player) bool { return p.ID == g.chooser })
	finalistsOnly := g.hasPositiveScore()
	for n := 1; n <= len(g.players); n++ {
		next := g.players[(i+n)%len(g.players)]
		if next.Online && g.playing(next) && (!finalistsOnly || next.Score > 0) {
			g.chooser = next.ID
			break
		}
	}
	g.turn++
	return nil
}

func (g *Game) pickFinal(now time.Time) {
	for i, t := range g.board {
		for j := range t.Cells {
			if g.available(i, j) {
				g.pick(i, j, now)
				return
			}
		}
	}
}

func (g *Game) afterReveal(now time.Time) {
	if g.play.answerPart < len(g.play.answers) {
		g.play.answerPart++
		g.showAnswer(now)
		return
	}

	g.clearPlay()
	for i, t := range g.board {
		for j := range t.Cells {
			if g.available(i, j) {
				if g.pack.Rounds[g.round].Final {
					g.pick(i, j, now)
				} else {
					g.enter("board")
				}
				return
			}
		}
	}
	g.startRound(g.round+1, now)
}
