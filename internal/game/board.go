package game

import (
	"errors"
	"slices"
	"time"
)

func (g *Game) clearPlay() {
	g.play = nil
	for _, p := range g.players {
		*p = Player{
			ID: p.ID, Name: p.Name, Role: p.Role, Online: p.Online, Score: p.Score,
			finalSeat: p.finalSeat, Finalist: p.Finalist, Waiting: p.Waiting,
		}
	}
}

func (g *Game) finish() {
	g.clearPlay()
	for _, p := range g.players {
		p.finalSeat, p.Finalist = false, false
	}
	g.chooser, g.board = "", nil
	g.pausedAt = time.Time{}
	g.enter("finished")
}

func (g *Game) reset() {
	g.finish()
	g.round, g.solo = 0, false
	for _, p := range g.players {
		p.Score = 0
		p.Waiting = false
	}
	g.phase = "lobby"
}

// A disconnect never costs a finalist their seat. Players joining after the
// round started cannot qualify, even if nobody had a positive score.
func (g *Game) canPlayRound(p *Player) bool {
	return g.playing(p) && (g.board == nil || !g.pack.Rounds[g.round].Final || p.Finalist)
}

func (g *Game) refreshFinalists() {
	positive := slices.ContainsFunc(g.players, func(p *Player) bool {
		return p.finalSeat && p.Score > 0
	})
	for _, p := range g.players {
		p.Finalist = p.finalSeat && (!positive || p.Score > 0)
	}
	if !g.canPlayRound(g.player(g.chooser)) {
		g.chooser = g.firstPlayer()
	}
}

func (g *Game) firstPlayer() string {
	var first *Player
	for _, p := range g.players {
		if !g.canPlayRound(p) {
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
				row.Cells[k] = Cell{Price: min(q.Price, scoreLimit)}
				if q.Price >= 0 {
					row.Eliminated = false
				}
			}
			g.board[j] = row
		}
		if g.themeCount() == 0 {
			continue
		}
		for _, p := range g.players {
			p.finalSeat, p.Finalist = r.Final && g.playing(p), false
			if !r.Final {
				p.Waiting = false
			}
		}
		if !r.Final {
			g.chooser = g.firstPlayer()
			g.enter("board")
			return
		}
		g.chooser = ""
		g.refreshFinalists()
		if g.themeCount() > 1 {
			g.enter("eliminate")
		} else {
			g.pickFinal(now)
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
	for n := 1; n <= len(g.players); n++ {
		next := g.players[(i+n)%len(g.players)]
		if next.Online && g.canPlayRound(next) {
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
			if !g.available(i, j) {
				continue
			}
			if !g.pack.Rounds[g.round].Final {
				g.enter("board")
				return
			}
			// Later questions cannot bring back an eliminated player.
			for _, p := range g.players {
				p.finalSeat = p.Finalist
			}
			g.refreshFinalists()
			g.pick(i, j, now)
			return
		}
	}
	g.startRound(g.round+1, now)
}
